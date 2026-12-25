#ifndef LICH_BROWSER_H
#define LICH_BROWSER_H

#include <X11/Xlib.h>
#include <gtk/gtk.h>
#include <stdint.h>
#include <webkit2/webkit2.h>

// LichDialog is a JavaScript dialog the page waits on, held until answered.
typedef WebKitScriptDialog LichDialog;

// LichChooser is a file input asking for files, held until answered.
typedef WebKitFileChooserRequest LichChooser;

// LichPage is what a page's tabs share: cookies and storage, its scripts, its
// downloads. key is the Go page's, which a callback names it by.
typedef struct LichTab LichTab;

// LichStore is a directory that keeps cookies and storage, shared by the
// pages on it.
typedef struct LichStore LichStore;

typedef struct {
	WebKitWebContext *context;
	WebKitUserContentManager *content;
	WebKitSettings *settings;
	// store is NULL for a page that keeps nothing.
	LichStore *store;
	uintptr_t key;
	// popped is the page's own window while it is popped out, showing
	// shown's view.
	GtkWidget *popped;
	LichTab *shown;
} LichPage;

// LichTab is one tab: its X window, which the window reparents into its own,
// and the view GTK draws there; with no X display, xid is 0 and holder a
// GtkOffscreenWindow whose frames the window draws. width and height are its
// size off screen, in device pixels.
struct LichTab {
	Display *x;
	Window xid;
	GdkWindow *window;
	GtkWidget *holder;
	GtkWidget *view;
	LichPage *page;
	uintptr_t key;
	int width, height;
	int embedded;
	// inspector: view is a page's WebKit inspector, not a page.
	int inspector;
};

LichStore *lich_store_open(const char *dir, WebKitWebContext **context);
void lich_store_close(LichStore *store);
LichStore *lich_store_hold(const char *dir);
void lich_store_clear(LichStore *store, uintptr_t handle);
void lich_store_when_ready(LichStore *store, uintptr_t handle);

void lich_browser_invoke(uintptr_t handle);
int lich_browser_init(void);
int lich_browser_offscreen(void);
void lich_browser_main(void);
void lich_browser_quit(void);
void lich_browser_set_app(uint64_t xid);

LichPage *lich_page_new(uintptr_t key, const char *script);
void lich_page_free(LichPage *page);
LichPage *lich_page_move(LichPage *page, const char *dir);
void lich_page_moved(LichPage *from);
int lich_page_kept(LichPage *page);
void lich_page_when_ready(LichPage *page, uintptr_t handle);
int lich_page_popped(LichPage *page);
void lich_free(void *p);

LichTab *lich_tab_new(LichPage *page, WebKitWebView *related, uintptr_t key, int width, int height);
void lich_tab_close(LichTab *tab);
uint64_t lich_tab_xid(LichTab *tab);
void lich_tab_close_inspector(LichTab *tab);
void lich_tab_resize(LichTab *tab, int width, int height);
void lich_tab_zoom(LichTab *tab, double scale);
void lich_tab_navigate(LichTab *tab, const char *url);
void lich_tab_reload(LichTab *tab);
void lich_tab_back(LichTab *tab);
void lich_tab_forward(LichTab *tab);
void lich_tab_inspect(LichTab *tab);
void lich_tab_allow(LichTab *tab, const char *leaf, const char *host, const char *uri);
void lich_tab_eval(LichTab *tab, const char *program, const char *body, uintptr_t handle);
int lich_js_parses(const char *code);
void lich_tab_snapshot(LichTab *tab, uintptr_t handle);
void lich_tab_run(LichTab *tab, const char *script);
void lich_tab_draw(LichTab *tab, const char *script, uintptr_t key);
const char *lich_tab_uri(LichTab *tab);
const char *lich_tab_title(LichTab *tab);
int lich_tab_loading(LichTab *tab);
unsigned char *lich_tab_icon(LichTab *tab, int *length);
unsigned char *lich_tab_frame(LichTab *tab, int *width, int *height, int *stride);

void lich_tab_focus(LichTab *tab);
void lich_tab_mouse(LichTab *tab, int kind, double x, double y, guint button, guint state, double dx, double dy);
void lich_tab_key(LichTab *tab, int press, guint keyval, guint state);
void lich_tab_text(LichTab *tab, const char *text);
guint lich_keyval_for(gunichar c);

void lich_page_pop_out(LichPage *page, LichTab *tab, int width, int height);
void lich_page_show(LichPage *page, LichTab *tab);
void lich_page_pop_in(LichPage *page);
void lich_page_raise(LichPage *page);

void lich_dialog_answer(LichDialog *dialog, int accept, const char *text);
void lich_files_answer(LichChooser *request, const char **paths, int n);
#endif
