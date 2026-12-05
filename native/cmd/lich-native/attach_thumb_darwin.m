// QLThumbnailGenerator for attach_thumb_darwin.go.

#import <Foundation/Foundation.h>
#import <QuickLookThumbnailing/QuickLookThumbnailing.h>

// lichThumbWrite writes path's thumbnail, at most edge pixels a side, as a PNG
// at out: 0 written, 1 no thumbnail, 2 no answer in timeoutMs.
int lichThumbWrite(const char *path, const char *out, int edge, long long timeoutMs) {
	@autoreleasepool {
		NSURL *in = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		NSURL *to = [NSURL fileURLWithPath:[NSString stringWithUTF8String:out]];
		// Thumbnail alone: the icon representation would picture every file.
		QLThumbnailGenerationRequest *request =
		    [[QLThumbnailGenerationRequest alloc] initWithFileAtURL:in
		                                                       size:CGSizeMake(edge, edge)
		                                                      scale:1
		                                        representationTypes:QLThumbnailGenerationRequestRepresentationTypeThumbnail];
		dispatch_semaphore_t done = dispatch_semaphore_create(0);
		__block int result = 1;
		QLThumbnailGenerator *generator = QLThumbnailGenerator.sharedGenerator;
		[generator saveBestRepresentationForRequest:request
		                                toFileAtURL:to
		                            withContentType:@"public.png"
		                          completionHandler:^(NSError *error) {
			                          if (error == nil) {
				                          result = 0;
			                          }
			                          dispatch_semaphore_signal(done);
		                          }];
		if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, timeoutMs * NSEC_PER_MSEC)) != 0) {
			[generator cancelRequest:request];
			return 2;
		}
		return result;
	}
}
