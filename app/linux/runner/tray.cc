#include "tray.h"

#include <libayatana-appindicator/app-indicator.h>

#include <string>

#include "hotkey.h"

namespace {

GtkApplication* app = nullptr;
GtkWindow* window = nullptr;
FlMethodChannel* channel = nullptr;
AppIndicator* indicator = nullptr;

const char* text_of(FlValue* args, const char* name) {
  FlValue* value = args != nullptr && fl_value_get_type(args) == FL_VALUE_TYPE_MAP
                       ? fl_value_lookup_string(args, name)
                       : nullptr;
  return value != nullptr && fl_value_get_type(value) == FL_VALUE_TYPE_STRING ? fl_value_get_string(value) : "";
}

// Does what a line of the menu or a button of a message stands for. Most of it is in lib/main.dart.
void act(const char* what) {
  if (g_strcmp0(what, "open") == 0) {
    gtk_window_present(window);
  } else if (g_strcmp0(what, "exit") == 0) {
    g_application_quit(G_APPLICATION(app));
  } else {
    g_autoptr(FlValue) value = fl_value_new_string(what);
    fl_method_channel_invoke_method(channel, "do", value, nullptr, nullptr, nullptr);
  }
}

// A menu here has no place on the right, so a hint follows the title.
void add(GtkWidget* menu, FlValue* line) {
  const char* title = text_of(line, "title");
  const char* does = text_of(line, "do");
  if (*title == 0) {
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), gtk_separator_menu_item_new());
    return;
  }
  std::string text = title;
  if (*text_of(line, "hint") != 0) text += std::string(" · ") + text_of(line, "hint");
  FlValue* tick = fl_value_lookup_string(line, "tick");
  GtkWidget* item;
  if (tick != nullptr && fl_value_get_type(tick) == FL_VALUE_TYPE_BOOL) {
    item = gtk_check_menu_item_new_with_label(text.c_str());
    gtk_check_menu_item_set_draw_as_radio(GTK_CHECK_MENU_ITEM(item), TRUE);
    gtk_check_menu_item_set_active(GTK_CHECK_MENU_ITEM(item), fl_value_get_bool(tick));
  } else {
    item = gtk_menu_item_new_with_label(text.c_str());
  }
  gtk_widget_set_sensitive(item, *does != 0);
  g_signal_connect_data(
      item, "activate", G_CALLBACK(+[](GtkMenuItem*, gpointer what) { act(static_cast<const char*>(what)); }),
      g_strdup(does), [](gpointer what, GClosure*) { g_free(what); }, static_cast<GConnectFlags>(0));
  gtk_menu_shell_append(GTK_MENU_SHELL(menu), item);
}

std::string pictures() {
  g_autofree gchar* program = g_file_read_link("/proc/self/exe", nullptr);
  g_autofree gchar* folder = g_path_get_dirname(program != nullptr ? program : ".");
  return std::string(folder) + "/data/tray";
}

void show(FlValue* args) {
  const std::string icon = std::string("vpnhub-") + text_of(args, "look");
  const char* tip = text_of(args, "tip");
  if (indicator == nullptr) {
    indicator = app_indicator_new_with_path(APPLICATION_ID, icon.c_str(), APP_INDICATOR_CATEGORY_APPLICATION_STATUS,
                                            pictures().c_str());
    app_indicator_set_status(indicator, APP_INDICATOR_STATUS_ACTIVE);
  }
  app_indicator_set_icon_full(indicator, icon.c_str(), tip);
  app_indicator_set_title(indicator, tip);

  GtkWidget* menu = gtk_menu_new();
  FlValue* lines = fl_value_lookup_string(args, "menu");
  for (size_t i = 0; i < fl_value_get_length(lines); i++) add(menu, fl_value_get_list_value(lines, i));
  gtk_widget_show_all(menu);
  app_indicator_set_menu(indicator, GTK_MENU(menu));  // the old menu goes away with its last owner
}

void notify(FlValue* args) {
  if (gtk_widget_get_visible(GTK_WIDGET(window)) && gtk_window_is_active(window)) return;  // it is in the window
  g_autoptr(GNotification) message = g_notification_new(text_of(args, "title"));
  g_notification_set_body(message, text_of(args, "text"));
  FlValue* buttons = fl_value_lookup_string(args, "buttons");
  for (size_t i = 0; i < fl_value_get_length(buttons); i++) {
    FlValue* button = fl_value_get_list_value(buttons, i);
    g_notification_add_button_with_target(message, text_of(button, "title"), "app.do", "s", text_of(button, "do"));
  }
  const bool brief = *text_of(args, "brief") != 0;
  g_application_withdraw_notification(G_APPLICATION(app), brief ? "state" : "brief");
  g_application_send_notification(G_APPLICATION(app), brief ? "brief" : "state", message);
  if (!brief) return;
  static guint end = 0;  // a brief message does not stay in the list of messages
  if (end != 0) g_source_remove(end);
  end = g_timeout_add_seconds(
      6,
      [](gpointer) -> gboolean {
        g_application_withdraw_notification(G_APPLICATION(app), "brief");
        end = 0;
        return G_SOURCE_REMOVE;
      },
      nullptr);
}

void on_call(FlMethodChannel*, FlMethodCall* call, gpointer) {
  const gchar* name = fl_method_call_get_name(call);
  FlValue* args = fl_method_call_get_args(call);
  if (g_strcmp0(name, "tray") == 0) {
    show(args);
  } else if (g_strcmp0(name, "notify") == 0) {
    notify(args);
  } else if (g_strcmp0(name, "show") == 0) {
    gtk_window_present(window);
  } else if (g_strcmp0(name, "hotkey") == 0) {
    g_autoptr(FlValue) answer = fl_value_new_string(hotkey_take(fl_value_get_string(args), [] { act("hotkey"); }));
    fl_method_call_respond_success(call, answer, nullptr);
    return;
  } else {
    fl_method_call_respond_not_implemented(call, nullptr);
    return;
  }
  fl_method_call_respond_success(call, nullptr, nullptr);
}

}  // namespace

void tray_connect(GtkApplication* application, GtkWindow* main_window, FlView* view) {
  app = application;
  window = main_window;
  g_autoptr(GSimpleAction) action = g_simple_action_new("do", G_VARIANT_TYPE_STRING);
  g_signal_connect(action, "activate", G_CALLBACK(+[](GSimpleAction*, GVariant* what, gpointer) {
                     act(g_variant_get_string(what, nullptr));
                   }),
                   nullptr);
  g_action_map_add_action(G_ACTION_MAP(app), G_ACTION(action));
  g_autoptr(FlStandardMethodCodec) codec = fl_standard_method_codec_new();
  channel = fl_method_channel_new(fl_engine_get_binary_messenger(fl_view_get_engine(view)), "vpnhub",
                                  FL_METHOD_CODEC(codec));
  fl_method_channel_set_method_call_handler(channel, on_call, nullptr, nullptr);
}

bool tray_is_shown() {
  gboolean connected = FALSE;
  if (indicator != nullptr) g_object_get(indicator, "connected", &connected, nullptr);
  return connected;
}

void tray_open_link(const char* link) {
  g_autoptr(FlValue) value = fl_value_new_string(link);
  fl_method_channel_invoke_method(channel, "link", value, nullptr, nullptr, nullptr);
}
