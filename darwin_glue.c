//go:build darwin

// 见 darwin_glue.h。这里只允许纯 C：不 include Foundation/AppKit 头
// （那些是 Objective-C 头），需要的类名、选择器、常量都按字符串传。
//
// #cgo darwin LDFLAGS: -framework Cocoa
#include <objc/runtime.h>
#include <stdlib.h>
#include <string.h>
#include "darwin_glue.h"

extern void objc_msgSend(void);

// id / SEL / Class / IMP / BOOL 由 <objc/objc.h> 提供，这里不能再 typedef 一遍
typedef long NSInteger;

static SEL S(const char *n) { return (SEL)sel_registerName(n); }
static id C(const char *n) { return (id)objc_getClass(n); }

void *ipw_cls(const char *name) { return C(name); }
void *ipw_sel(const char *name) { return S(name); }

void *ipw_msg0(void *o, const char *sel) {
	return ((id(*)(id, SEL))objc_msgSend)(o, S(sel));
}

void *ipw_msg1(void *o, const char *sel, void *a) {
	return ((id(*)(id, SEL, id))objc_msgSend)(o, S(sel), a);
}

void ipw_set_str(void *o, const char *sel, const char *v) {
	id s = ((id(*)(id, SEL, const char *))objc_msgSend)(C("NSString"), S("stringWithUTF8String:"), v);
	((void(*)(id, SEL, id))objc_msgSend)(o, S(sel), s);
}

void ipw_set_dbl(void *o, const char *sel, double v) {
	((void(*)(id, SEL, double))objc_msgSend)(o, S(sel), v);
}

void ipw_set_int(void *o, const char *sel, long v) {
	((void(*)(id, SEL, NSInteger))objc_msgSend)(o, S(sel), (NSInteger)v);
}

long ipw_get_int(void *o, const char *sel) {
	return (long)((NSInteger(*)(id, SEL))objc_msgSend)(o, S(sel));
}

/* 语言 / 主题菜单项用 tag 区分：C 侧记一下最后一次点的是哪一项 */
static int ipwTag = 0;
int ipw_last_tag(void) { return ipwTag; }

/* 整个窗口的深浅色外观：让原生按钮、弹窗跟着主题走 */
void ipw_set_appearance(void *win, int dark) {
	id cls = C("NSAppearance");
	id app = ((id(*)(id, SEL, id))objc_msgSend)(cls, S("appearanceNamed:"),
	    ipw_str(dark ? "NSAppearanceNameDarkAqua" : "NSAppearanceNameAqua"));
	if (app) ipw_set_obj(win, "setAppearance:", app);
}

void ipw_set_bool(void *o, const char *sel, int v) {
	((void(*)(id, SEL, signed char))objc_msgSend)(o, S(sel), (signed char)(v ? 1 : 0));
}

void ipw_set_obj(void *o, const char *sel, void *v) {
	((void(*)(id, SEL, id))objc_msgSend)(o, S(sel), v);
}

// NSRect 传值：ABI 上是两个 NSPoint/NSSize 结构体，layout 与本结构一致
void ipw_set_rect(void *o, const char *sel, double x, double y, double w, double h) {
	IPWRect r;
	r.x = x; r.y = y; r.w = w; r.h = h;
	((void(*)(id, SEL, IPWRect))objc_msgSend)(o, S(sel), r);
}

void ipw_set_point(void *o, const char *sel, double x, double y) {
	IPWPoint p;
	p.x = x; p.y = y;
	((void(*)(id, SEL, IPWPoint))objc_msgSend)(o, S(sel), p);
}

void *ipw_str(const char *utf8) {
	return ((id(*)(id, SEL, const char *))objc_msgSend)(C("NSString"), S("stringWithUTF8String:"), utf8);
}

void *ipw_color(double r, double g, double b, double a) {
	return ((id(*)(id, SEL, double, double, double, double))objc_msgSend)(
	    C("NSColor"), S("colorWithSRGBRed:green:blue:alpha:"), r, g, b, a);
}

// weight: 0 常规 / 1 中等 / 2 粗体
static void *font_weight(double size, int weight) {
	double w = 0.0;
	if (weight == 1) w = 0.23;
	if (weight == 2) w = 0.4;
	return ((id(*)(id, SEL, double, double))objc_msgSend)(C("NSFont"), S("systemFontOfSize:weight:"), size, w);
}

void *ipw_font(double size, int weight) { return font_weight(size, weight); }

void *ipw_mono_font(double size, int weight) {
	double w = 0.0;
	if (weight == 1) w = 0.23;
	if (weight == 2) w = 0.4;
	id f = ((id(*)(id, SEL, double, double))objc_msgSend)(
	    C("NSFont"), S("monospacedSystemFontOfSize:weight:"), size, w);
	if (f == NULL) f = font_weight(size, weight);
	return f;
}

void *ipw_app(void) { return ipw_msg0(C("NSApplication"), "sharedApplication"); }
void ipw_set_policy(void *app, long p) { ipw_set_int(app, "setActivationPolicy:", p); }
void ipw_set_app_delegate(void *app, void *d) { ipw_set_obj(app, "setDelegate:", d); }
void ipw_activate(void *app) { ipw_set_bool(app, "activateIgnoringOtherApps:", 1); }
void ipw_run(void *app) { ((void(*)(id, SEL))objc_msgSend)(app, S("run")); }
void ipw_terminate(void *app) { ((void(*)(id, SEL, id))objc_msgSend)(app, S("terminate:"), (id)NULL); }

// 无边框样式位：Titled 1 | Closable 2 | Miniaturizable 4（不含 Resizable → 没有最大化/缩放）
void *ipw_window(double w, double h, const char *title) {
	id win = ((id(*)(id, SEL))objc_msgSend)(C("NSWindow"), S("alloc"));
	IPWRect r;
	r.x = 0; r.y = 0; r.w = w; r.h = h;
	// initWithContentRect:styleMask:backing:defer:
	win = ((id(*)(id, SEL, IPWRect, unsigned long, unsigned long, signed char))objc_msgSend)(
	    win, S("initWithContentRect:styleMask:backing:defer:"), r, 1UL | 2UL | 4UL, 2UL, 0);
	id t = ipw_str(title);
	((void(*)(id, SEL, id))objc_msgSend)(win, S("setTitle:"), t);
	((void(*)(id, SEL, id))objc_msgSend)(win, S("setReleasedWhenClosed:"), (id)0);
	return win;
}

void *ipw_view(double x, double y, double w, double h) {
	id v = ((id(*)(id, SEL))objc_msgSend)(C("NSView"), S("alloc"));
	IPWRect r;
	r.x = x; r.y = y; r.w = w; r.h = h;
	return ((id(*)(id, SEL, IPWRect))objc_msgSend)(v, S("initWithFrame:"), r);
}

void *ipw_label(const char *text, double size, int weight, int mono) {
	id l = ((id(*)(id, SEL, id))objc_msgSend)(C("NSTextField"), S("labelWithString:"), ipw_str(text));
	ipw_set_obj(l, "setFont:", mono ? ipw_mono_font(size, weight) : ipw_font(size, weight));
	return l;
}

void *ipw_button(const char *title, void *target, const char *action, double x, double y, double w, double h) {
	id b = ((id(*)(id, SEL, id, id, SEL))objc_msgSend)(
	    C("NSButton"), S("buttonWithTitle:target:action:"), ipw_str(title), target, S(action));
	ipw_set_rect(b, "setFrame:", x, y, w, h);
	ipw_set_int(b, "setBezelStyle:", 1); // 圆角
	return b;
}

void *ipw_box(double x, double y, double w, double h, void *fill, void *border) {
	id b = ((id(*)(id, SEL))objc_msgSend)(C("NSBox"), S("alloc"));
	IPWRect r;
	r.x = x; r.y = y; r.w = w; r.h = h;
	b = ((id(*)(id, SEL, IPWRect))objc_msgSend)(b, S("initWithFrame:"), r);
	ipw_set_int(b, "setBoxType:", 4); // NSBoxCustom
	ipw_set_int(b, "setTitlePosition:", 0);
	ipw_set_dbl(b, "setCornerRadius:", 8.0);
	ipw_set_dbl(b, "setBorderWidth:", 1.0);
	if (fill) ipw_set_obj(b, "setFillColor:", fill);
	if (border) ipw_set_obj(b, "setBorderColor:", border);
	return b;
}

void ipw_add(void *parent, void *child) {
	((void(*)(id, SEL, id))objc_msgSend)(parent, S("addSubview:"), child);
}

void ipw_show(void *win) {
	((void(*)(id, SEL, id))objc_msgSend)(win, S("makeKeyAndOrderFront:"), (id)NULL);
	ipw_set_bool(win, "setIsVisible:", 1);
}

void ipw_hide(void *win) { ((void(*)(id, SEL, id))objc_msgSend)(win, S("orderOut:"), (id)NULL); }
void ipw_redraw(void *view) { ipw_set_bool(view, "setNeedsDisplay:", 1); }

void *ipw_timer(double sec, void *target, const char *sel) {
	return ((id(*)(id, SEL, double, id, SEL, id, signed char))objc_msgSend)(
	    C("NSTimer"), S("scheduledTimerWithTimeInterval:target:selector:userInfo:repeats:"),
	    sec, target, S(sel), (id)NULL, 1);
}

void *ipw_menu(void) {
	return ((id(*)(id, SEL))objc_msgSend)(((id(*)(id, SEL))objc_msgSend)(C("NSMenu"), S("alloc")), S("init"));
}

void *ipw_menu_item(const char *title, void *target, const char *action) {
	id it = ((id(*)(id, SEL))objc_msgSend)(C("NSMenuItem"), S("alloc"));
	// initWithTitle:action:keyEquivalent:
	it = ((id(*)(id, SEL, id, SEL, id))objc_msgSend)(
	    it, S("initWithTitle:action:keyEquivalent:"), ipw_str(title), S(action), ipw_str(""));
	if (target) ipw_set_obj(it, "setTarget:", target);
	return it;
}

void ipw_menu_add(void *menu, void *item) {
	((void(*)(id, SEL, id))objc_msgSend)(menu, S("addItem:"), item);
}

void ipw_menu_sep(void *menu) {
	id sep = ((id(*)(id, SEL))objc_msgSend)(C("NSMenuItem"), S("separatorItem"));
	ipw_menu_add(menu, sep);
}

void *ipw_status_item(void *menu) {
	id bar = ipw_msg0(C("NSStatusBar"), "systemStatusBar");
	// statusItemWithLength: NSVariableStatusItemLength == -1
	id item = ((id(*)(id, SEL, double))objc_msgSend)(bar, S("statusItemWithLength:"), -1.0);
	if (menu) ipw_set_obj(item, "setMenu:", menu);
	return item;
}

void ipw_status_title(void *item, const char *title) {
	id btn = ipw_msg0(item, "button");
	if (btn) ipw_set_str(btn, "setTitle:", title);
}

int ipw_alert(const char *title, const char *msg, const char *b1, const char *b2) {
	id a = ((id(*)(id, SEL))objc_msgSend)(C("NSAlert"), S("alloc"));
	a = ((id(*)(id, SEL))objc_msgSend)(a, S("init"));
	ipw_set_str(a, "setMessageText:", title);
	ipw_set_str(a, "setInformativeText:", msg);
	((id(*)(id, SEL, id))objc_msgSend)(a, S("addButtonWithTitle:"), ipw_str(b1));
	((id(*)(id, SEL, id))objc_msgSend)(a, S("addButtonWithTitle:"), ipw_str(b2));
	NSInteger r = ((NSInteger(*)(id, SEL))objc_msgSend)(a, S("runModal"));
	((void(*)(id, SEL))objc_msgSend)(a, S("release"));
	return (int)r; // 1 = 第一个按钮，2 = 第二个
}

/* ---------------------------------------------------------------- 事件回调 */

static void m_detect(id s, SEL c, id a) { (void)s; (void)c; (void)a; ipwEventGo(1); }
static void m_copy(id s, SEL c, id a) { (void)s; (void)c; (void)a; ipwEventGo(2); }
static void m_opendir(id s, SEL c, id a) { (void)s; (void)c; (void)a; ipwEventGo(3); }
static void m_plus(id s, SEL c, id a) { (void)s; (void)c; (void)a; ipwEventGo(4); }
static void m_minus(id s, SEL c, id a) { (void)s; (void)c; (void)a; ipwEventGo(5); }
static void m_show(id s, SEL c, id a) { (void)s; (void)c; (void)a; ipwEventGo(6); }
static void m_quit(id s, SEL c, id a) { (void)s; (void)c; (void)a; ipwEventGo(7); }
static void m_resetask(id s, SEL c, id a) { (void)s; (void)c; (void)a; ipwEventGo(8); }
static void m_tick(id s, SEL c, id a) { (void)s; (void)c; (void)a; ipwEventGo(9); }
static void m_interval(id s, SEL c, id a) { (void)s; (void)c; (void)a; ipwEventGo(10); }
/* 语言 / 主题：先记下菜单项的 tag，再回调 Go（tag 0..3 = 语言，10..12 = 主题） */
static void m_lang(id s, SEL c, id a) { (void)s; (void)c; ipwTag = (int)ipw_get_int(a, "tag"); ipwEventGo(11); }
static void m_theme(id s, SEL c, id a) { (void)s; (void)c; ipwTag = (int)ipw_get_int(a, "tag"); ipwEventGo(12); }

static signed char m_shouldclose(id s, SEL c, id a) { (void)s; (void)c; (void)a; return (signed char)ipwShouldCloseGo(); }
static signed char m_afterclose(id s, SEL c, id a) { (void)s; (void)c; (void)a; return 0; } // 关窗不退出

int ipw_register_target(void) {
	Class base = (Class)C("NSObject");
	Class cls = objc_allocateClassPair(base, "IPWTarget", 0);
	if (cls == NULL) return 0; // 已经注册过
	class_addMethod(cls, S("onDetect:"), (IMP)m_detect, "v@:@");
	class_addMethod(cls, S("onCopy:"), (IMP)m_copy, "v@:@");
	class_addMethod(cls, S("onOpenDir:"), (IMP)m_opendir, "v@:@");
	class_addMethod(cls, S("onPlus:"), (IMP)m_plus, "v@:@");
	class_addMethod(cls, S("onMinus:"), (IMP)m_minus, "v@:@");
	class_addMethod(cls, S("onShow:"), (IMP)m_show, "v@:@");
	class_addMethod(cls, S("onQuit:"), (IMP)m_quit, "v@:@");
	class_addMethod(cls, S("onResetAsk:"), (IMP)m_resetask, "v@:@");
	class_addMethod(cls, S("onTick:"), (IMP)m_tick, "v@:@");
	class_addMethod(cls, S("onInterval:"), (IMP)m_interval, "v@:@");
	class_addMethod(cls, S("onLang:"), (IMP)m_lang, "v@:@");
	class_addMethod(cls, S("onTheme:"), (IMP)m_theme, "v@:@");
	class_addMethod(cls, S("windowShouldClose:"), (IMP)m_shouldclose, "c@:@");
	class_addMethod(cls, S("applicationShouldTerminateAfterLastWindowClosed:"), (IMP)m_afterclose, "c@:@");
	objc_registerClassPair(cls);
	return 1;
}

void *ipw_new_target(void) {
	id o = ((id(*)(id, SEL))objc_msgSend)(C("IPWTarget"), S("alloc"));
	return ((id(*)(id, SEL))objc_msgSend)(o, S("init"));
}

void ipw_pasteboard_set(const char *utf8) {
	id pb = ipw_msg0(C("NSPasteboard"), "generalPasteboard");
	ipw_msg0(pb, "clearContents");
	id s = ipw_str(utf8);
	id t = ipw_str("public.utf8-plain-text");
	/* setString:forType: */
	((signed char(*)(id, SEL, id, id))objc_msgSend)(pb, S("setString:forType:"), s, t);
}