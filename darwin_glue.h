// macOS 平台胶水：用纯 C 调 Objective-C 运行时，避免引入 .m 文件与第三方库。
//
// 所有对象都是 id（void*），消息发送通过 objc_msgSend 的强转调用完成，
// 这是 ObjC 运行时的公开 C 接口，不依赖任何 Go 侧的 ObjC 封装。

typedef struct {
	double x, y, w, h;
} IPWRect;

// NSPoint 传值用（匿名结构体在 C 里是两个不同类型，必须给名字）
typedef struct {
	double x, y;
} IPWPoint;

// Objective-C 对象在 Go 侧的句柄（cgo 只认头文件里的类型，所以必须在这里声明）
typedef void *ipw_id;

void *ipw_cls(const char *name);
void *ipw_sel(const char *name);
void *ipw_msg0(void *o, const char *sel);
void *ipw_msg1(void *o, const char *sel, void *a);
void ipw_set_str(void *o, const char *sel, const char *v);
void ipw_set_dbl(void *o, const char *sel, double v);
void ipw_set_int(void *o, const char *sel, long v);
long ipw_get_int(void *o, const char *sel);
int ipw_last_tag(void);
void ipw_set_appearance(void *win, int dark);
void ipw_set_bool(void *o, const char *sel, int v);
void ipw_set_obj(void *o, const char *sel, void *v);
void ipw_set_rect(void *o, const char *sel, double x, double y, double w, double h);
void ipw_set_point(void *o, const char *sel, double x, double y);

void *ipw_str(const char *utf8);
void *ipw_color(double r, double g, double b, double a);
void *ipw_font(double size, int weight);
void *ipw_mono_font(double size, int weight);
void ipw_pasteboard_set(const char *utf8);

void *ipw_app(void);
void ipw_set_policy(void *app, long policy);
void ipw_set_app_delegate(void *app, void *d);
void ipw_activate(void *app);
void ipw_run(void *app);
void ipw_terminate(void *app);

void *ipw_window(double w, double h, const char *title);
void *ipw_view(double x, double y, double w, double h);
void *ipw_label(const char *text, double size, int weight, int mono);
void *ipw_button(const char *title, void *target, const char *action, double x, double y, double w, double h);
void *ipw_box(double x, double y, double w, double h, void *fill, void *border);
void ipw_add(void *parent, void *child);
void ipw_show(void *win);
void ipw_hide(void *win);
void ipw_redraw(void *view);

void *ipw_timer(double sec, void *target, const char *sel);
void *ipw_menu(void);
void *ipw_menu_item(const char *title, void *target, const char *action);
void ipw_menu_add(void *menu, void *item);
void ipw_menu_sep(void *menu);
void *ipw_status_item(void *menu);
void ipw_status_title(void *item, const char *title);

int ipw_alert(const char *title, const char *msg, const char *b1, const char *b2);
int ipw_register_target(void);
void *ipw_new_target(void);

/* 由 Go 侧 //export 生成，名字必须与 Go 函数名一致 */
void ipwEventGo(int code);
int ipwShouldCloseGo(void);
