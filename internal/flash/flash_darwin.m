//go:build darwin

// The on-screen badge: a borderless, click-through HUD panel that floats
// above everything (full-screen apps included) and never takes focus.

#import <Cocoa/Cocoa.h>

static NSPanel *panel = nil;
static NSImageView *glyph = nil;
static NSTextField *caption = nil;
static uint64_t generation = 0; // bumped per flash so a stale fade cannot hide a newer one

static const CGFloat kSide = 200;

static void build(void) {
	NSRect frame = NSMakeRect(0, 0, kSide, kSide);
	panel = [[NSPanel alloc] initWithContentRect:frame
	                                   styleMask:(NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel)
	                                     backing:NSBackingStoreBuffered
	                                       defer:NO];
	panel.opaque = NO;
	panel.backgroundColor = [NSColor clearColor];
	panel.hasShadow = NO;
	panel.level = NSScreenSaverWindowLevel;
	panel.ignoresMouseEvents = YES;
	panel.hidesOnDeactivate = NO;
	panel.releasedWhenClosed = NO;
	panel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces |
	                           NSWindowCollectionBehaviorFullScreenAuxiliary |
	                           NSWindowCollectionBehaviorStationary |
	                           NSWindowCollectionBehaviorIgnoresCycle;
	panel.appearance = [NSAppearance appearanceNamed:NSAppearanceNameVibrantDark];

	NSVisualEffectView *bg = [[NSVisualEffectView alloc] initWithFrame:frame];
	bg.material = NSVisualEffectMaterialHUDWindow;
	bg.blendingMode = NSVisualEffectBlendingModeBehindWindow;
	bg.state = NSVisualEffectStateActive;
	bg.wantsLayer = YES;
	bg.layer.cornerRadius = 28;
	bg.layer.masksToBounds = YES;
	panel.contentView = bg;
	[bg release];

	glyph = [[NSImageView alloc] initWithFrame:NSMakeRect(0, 62, kSide, 112)];
	glyph.imageScaling = NSImageScaleNone;
	[bg addSubview:glyph];
	[glyph release];

	caption = [[NSTextField alloc] initWithFrame:NSMakeRect(0, 22, kSide, 30)];
	caption.editable = NO;
	caption.selectable = NO;
	caption.bordered = NO;
	caption.drawsBackground = NO;
	caption.alignment = NSTextAlignmentCenter;
	caption.font = [NSFont systemFontOfSize:22 weight:NSFontWeightSemibold];
	caption.textColor = [NSColor whiteColor];
	[bg addSubview:caption];
	[caption release];
}

// The screen the pointer is on: where the user is looking.
static NSScreen *targetScreen(void) {
	NSPoint mouse = [NSEvent mouseLocation];
	for (NSScreen *s in [NSScreen screens]) {
		if (NSMouseInRect(mouse, s.frame, NO)) return s;
	}
	return [NSScreen mainScreen];
}

void micoff_flash_show(int muted, const char *label, double hold, double fade) {
	NSString *text = [NSString stringWithUTF8String:label];
	// The main dispatch queue is drained even while a menu or modal window
	// is open, and this never blocks the caller.
	dispatch_async(dispatch_get_main_queue(), ^{
		if (panel == nil) build();

		NSImageSymbolConfiguration *cfg =
			[NSImageSymbolConfiguration configurationWithPointSize:76 weight:NSFontWeightMedium];
		NSImage *img = [NSImage imageWithSystemSymbolName:(muted ? @"mic.slash.fill" : @"mic.fill")
		                         accessibilityDescription:text];
		glyph.image = [img imageWithSymbolConfiguration:cfg];
		glyph.contentTintColor = muted ? [NSColor systemRedColor] : [NSColor whiteColor];
		caption.stringValue = text;

		NSRect vis = targetScreen().visibleFrame;
		[panel setFrameOrigin:NSMakePoint(NSMidX(vis) - kSide / 2, NSMidY(vis) - kSide / 2)];

		uint64_t mine = ++generation;
		[NSAnimationContext runAnimationGroup:^(NSAnimationContext *ctx) {
			ctx.duration = 0; // also cancels a fade still in flight
			panel.animator.alphaValue = 1;
		}];
		[panel orderFrontRegardless];

		dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(hold * NSEC_PER_SEC)),
		               dispatch_get_main_queue(), ^{
			if (mine != generation) return;
			[NSAnimationContext runAnimationGroup:^(NSAnimationContext *ctx) {
				ctx.duration = fade;
				panel.animator.alphaValue = 0;
			} completionHandler:^{
				if (mine == generation) [panel orderOut:nil];
			}];
		});
	});
}
