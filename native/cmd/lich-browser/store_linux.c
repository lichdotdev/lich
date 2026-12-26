#include "browser_linux.h"

#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <string.h>
#include <sys/file.h>
#include <unistd.h>

extern void lichStoreReady(uintptr_t handle);

// Two data managers on one directory lose each other's cookies and
// localStorage, in one process or in two (measured on WebKitGTK 2.54), so
// the pages of a directory share its LichStore, and lock keeps another
// lich-browser off it.
struct LichStore {
	char *dir;
	WebKitWebsiteDataManager *manager;
	WebKitCookieManager *cookies;
	int lock;
	// refs are the pages on it and the calls WebKit has not answered.
	int refs;
	// restoring are the session cookies still going back in, and waiting
	// the handles told once none is.
	int restoring;
	GArray *waiting;
	// clearing are the handles told once the store is let go of.
	GArray *clearing;
	// saving: the session cookies are being read to be written; changed:
	// a cookie changed meanwhile.
	int saving, changed;
};

// stores are the ones open, by directory.
static GHashTable *stores;

static char *in(LichStore *s, const char *name) { return g_build_filename(s->dir, name, NULL); }

static void tell(GArray *handles) {
	for (guint i = 0; i < handles->len; i++) {
		lichStoreReady(g_array_index(handles, uintptr_t, i));
	}
	g_array_set_size(handles, 0);
}

static void unref(LichStore *s) {
	if (--s->refs > 0) {
		return;
	}
	g_hash_table_remove(stores, s->dir);
	g_signal_handlers_disconnect_by_data(s->cookies, s);
	g_object_unref(s->manager);
	close(s->lock);
	tell(s->clearing);
	g_array_unref(s->clearing);
	g_array_unref(s->waiting);
	g_free(s->dir);
	g_free(s);
}

static gboolean unref_now(gpointer store) {
	unref(store);
	return G_SOURCE_REMOVE;
}

// answered drops the ref of a call WebKit answered, once its task let go of
// the cookie manager: one that outlives its data manager crashes as it goes.
static void answered(LichStore *s) { g_idle_add_full(G_PRIORITY_DEFAULT, unref_now, s, NULL); }

// WebKit's cookie file leaves out the cookies with no expiry date, which end
// with a browser's session and which many sites sign a person in with: they
// go to a file of lich's own beside it. Nothing here logs a cookie.
#define SESSION_COOKIES "session-cookies"

static void write_cookies(LichStore *s, GList *all) {
	GKeyFile *file = g_key_file_new();
	int n = 0;
	for (GList *l = all; l; l = l->next) {
		SoupCookie *c = l->data;
		if (soup_cookie_get_expires(c)) {
			continue;
		}
		char *group = g_strdup_printf("%d", n++);
		// Escaped: a cookie may hold bytes that are no UTF-8.
		char *value = g_strescape(soup_cookie_get_value(c), NULL);
		g_key_file_set_string(file, group, "name", soup_cookie_get_name(c));
		g_key_file_set_string(file, group, "value", value);
		g_key_file_set_string(file, group, "domain", soup_cookie_get_domain(c));
		g_key_file_set_string(file, group, "path", soup_cookie_get_path(c));
		g_key_file_set_boolean(file, group, "secure", soup_cookie_get_secure(c));
		g_key_file_set_boolean(file, group, "httpOnly", soup_cookie_get_http_only(c));
		g_key_file_set_integer(file, group, "sameSite", soup_cookie_get_same_site_policy(c));
		g_free(value);
		g_free(group);
	}
	gsize length;
	char *data = g_key_file_to_data(file, &length, NULL);
	char *path = in(s, SESSION_COOKIES);
	GError *error = NULL;
	if (!g_file_set_contents_full(path, data, length, G_FILE_SET_CONTENTS_CONSISTENT, 0600, &error)) {
		fprintf(stderr, "lich-browser: keep the session cookies: %s\n", error->message);
		g_error_free(error);
	}
	g_free(path);
	g_free(data);
	g_key_file_free(file);
}

static void save(LichStore *s);

static void saved(GObject *cookies, GAsyncResult *result, gpointer store) {
	LichStore *s = store;
	GError *error = NULL;
	GList *all = webkit_cookie_manager_get_all_cookies_finish(WEBKIT_COOKIE_MANAGER(cookies), result, &error);
	if (error) {
		fprintf(stderr, "lich-browser: read the cookies: %s\n", error->message);
		g_error_free(error);
	} else {
		write_cookies(s, all);
	}
	g_list_free_full(all, (GDestroyNotify)soup_cookie_free);
	s->saving = 0;
	if (s->changed) {
		save(s);
	}
	answered(s);
}

static void save(LichStore *s) {
	s->changed = s->saving;
	if (s->saving) {
		return;
	}
	s->saving = 1;
	s->refs++;
	webkit_cookie_manager_get_all_cookies(s->cookies, NULL, saved, s);
}

static void cookies_changed(WebKitCookieManager *cookies, gpointer store) {
	LichStore *s = store;
	// What is there is not all of them until the last ones are back.
	if (!s->restoring) {
		save(s);
	}
}

static void restored(GObject *cookies, GAsyncResult *result, gpointer store) {
	LichStore *s = store;
	GError *error = NULL;
	if (!webkit_cookie_manager_add_cookie_finish(WEBKIT_COOKIE_MANAGER(cookies), result, &error)) {
		fprintf(stderr, "lich-browser: put a session cookie back: %s\n", error ? error->message : "refused");
		g_clear_error(&error);
	}
	if (--s->restoring == 0) {
		tell(s->waiting);
	}
	answered(s);
}

static void restore(LichStore *s) {
	GKeyFile *file = g_key_file_new();
	char *path = in(s, SESSION_COOKIES);
	GError *error = NULL;
	if (!g_key_file_load_from_file(file, path, G_KEY_FILE_NONE, &error)) {
		if (!g_error_matches(error, G_FILE_ERROR, G_FILE_ERROR_NOENT)) {
			fprintf(stderr, "lich-browser: read the session cookies kept: %s\n", error->message);
		}
		g_error_free(error);
	}
	char **groups = g_key_file_get_groups(file, NULL);
	for (char **g = groups; *g; g++) {
		char *name = g_key_file_get_string(file, *g, "name", NULL);
		char *escaped = g_key_file_get_string(file, *g, "value", NULL);
		char *domain = g_key_file_get_string(file, *g, "domain", NULL);
		char *where = g_key_file_get_string(file, *g, "path", NULL);
		if (name && escaped && domain && where) {
			char *value = g_strcompress(escaped);
			SoupCookie *c = soup_cookie_new(name, value, domain, where, -1);
			soup_cookie_set_secure(c, g_key_file_get_boolean(file, *g, "secure", NULL));
			soup_cookie_set_http_only(c, g_key_file_get_boolean(file, *g, "httpOnly", NULL));
			soup_cookie_set_same_site_policy(c, g_key_file_get_integer(file, *g, "sameSite", NULL));
			s->restoring++;
			s->refs++;
			webkit_cookie_manager_add_cookie(s->cookies, c, NULL, restored, s);
			soup_cookie_free(c);
			g_free(value);
		}
		g_free(name);
		g_free(escaped);
		g_free(domain);
		g_free(where);
	}
	g_strfreev(groups);
	g_free(path);
	g_key_file_free(file);
}

static int take(const char *dir) {
	if (g_mkdir_with_parents(dir, 0700) != 0) {
		fprintf(stderr, "lich-browser: make %s: %s\n", dir, g_strerror(errno));
		return -1;
	}
	char *path = g_build_filename(dir, "lock", NULL);
	int lock = open(path, O_RDWR | O_CREAT | O_CLOEXEC, 0600);
	if (lock < 0 || flock(lock, LOCK_EX | LOCK_NB) != 0) {
		fprintf(stderr, "lich-browser: %s: %s; its pages keep nothing\n", path, g_strerror(errno));
		if (lock >= 0) {
			close(lock);
		}
		lock = -1;
	}
	g_free(path);
	return lock;
}

// WebKit holds an HTTP cache record, page body and Set-Cookie included, for a
// second or more before it writes it, and a clear does not cancel that: one
// landed after lich had deleted the store and checked it. No directory can be
// made under this path, which leaves the store without that cache alone: what
// a site keeps with the Cache API stays, in the base cache directory.
#define NO_DIRECTORY "/dev/null"

// new_store is the store at dir, NULL when it cannot be had: another
// lich-browser holds it, or the disk refused.
static LichStore *new_store(const char *dir) {
	int lock = take(dir);
	if (lock < 0) {
		return NULL;
	}
	LichStore *s = g_new0(LichStore, 1);
	s->dir = g_strdup(dir);
	s->lock = lock;
	s->waiting = g_array_new(FALSE, FALSE, sizeof(uintptr_t));
	s->clearing = g_array_new(FALSE, FALSE, sizeof(uintptr_t));
	char *data = in(s, "data"), *cache = in(s, "cache"), *cookies = in(s, "cookies.sqlite");
	s->manager = webkit_website_data_manager_new("base-data-directory", data, "base-cache-directory", cache,
	                                            "disk-cache-directory", NO_DIRECTORY, NULL);
	// On by default: an HTTP password would go to the system's keyring, which
	// deleting the directory does not reach.
	webkit_website_data_manager_set_persistent_credential_storage_enabled(s->manager, FALSE);
	s->cookies = webkit_website_data_manager_get_cookie_manager(s->manager);
	webkit_cookie_manager_set_persistent_storage(s->cookies, cookies, WEBKIT_COOKIE_PERSISTENT_STORAGE_SQLITE);
	g_signal_connect(s->cookies, "changed", G_CALLBACK(cookies_changed), s);
	g_free(data);
	g_free(cache);
	g_free(cookies);
	restore(s);
	return s;
}

// lich_store_open joins the store at dir, with a context on it for one page;
// NULL, and no context, when it cannot be had.
LichStore *lich_store_open(const char *dir, WebKitWebContext **context) {
	if (!stores) {
		stores = g_hash_table_new(g_str_hash, g_str_equal);
	}
	LichStore *s = g_hash_table_lookup(stores, dir);
	if (!s) {
		s = new_store(dir);
		if (!s) {
			return NULL;
		}
		g_hash_table_insert(stores, s->dir, s);
	}
	s->refs++;
	*context = webkit_web_context_new_with_website_data_manager(s->manager);
	// Its default is ~/.cache, outside the directory.
	char *icons = in(s, "icons");
	webkit_web_context_set_favicon_database_directory(*context, icons);
	g_free(icons);
	return s;
}

void lich_store_close(LichStore *s) { unref(s); }

LichStore *lich_store_hold(const char *dir) {
	LichStore *s = stores ? g_hash_table_lookup(stores, dir) : NULL;
	if (s) {
		s->refs++;
	}
	return s;
}

static void cleared(GObject *manager, GAsyncResult *result, gpointer store) {
	GError *error = NULL;
	if (!webkit_website_data_manager_clear_finish(WEBKIT_WEBSITE_DATA_MANAGER(manager), result, &error)) {
		fprintf(stderr, "lich-browser: clear the store: %s\n", error->message);
		g_error_free(error);
	}
	answered(store);
}

// WebKit's network process writes a store on its own time, past the last
// view on it; it answers a clear only once it is done with what it held. The
// clear also changes the cookies, which saves them: told on that answer, handle
// had the store deleted while the save put session-cookies back in it.
void lich_store_clear(LichStore *s, uintptr_t handle) {
	if (!s) {
		lichStoreReady(handle);
		return;
	}
	g_array_append_val(s->clearing, handle);
	webkit_website_data_manager_clear(s->manager, WEBKIT_WEBSITE_DATA_ALL, 0, NULL, cleared, s);
}

void lich_store_when_ready(LichStore *s, uintptr_t handle) {
	if (s && s->restoring) {
		g_array_append_val(s->waiting, handle);
		return;
	}
	lichStoreReady(handle);
}
