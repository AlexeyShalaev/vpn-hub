#include "tray.h"

#include <libayatana-appindicator/app-indicator.h>

#include <string>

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

void on_toggle(GtkMenuItem*, gpointer) {
  fl_method_channel_invoke_method(channel, "toggle", nullptr, nullptr, nullptr, nullptr);
}

void on_open(GtkMenuItem*, gpointer) { gtk_window_present(window); }

void on_exit(GtkMenuItem*, gpointer) { g_application_quit(G_APPLICATION(app)); }

void add(GtkWidget* menu, const char* title, GCallback action) {
  if (*title == 0) return;
  GtkWidget* item = gtk_menu_item_new_with_label(title);
  if (action == nullptr) {
    gtk_widget_set_sensitive(item, FALSE);
  } else {
    g_signal_connect(item, "activate", action, nullptr);
  }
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
  add(menu, tip, nullptr);
  gtk_menu_shell_append(GTK_MENU_SHELL(menu), gtk_separator_menu_item_new());
  add(menu, text_of(args, "toggle"), G_CALLBACK(on_toggle));
  add(menu, text_of(args, "open"), G_CALLBACK(on_open));
  gtk_menu_shell_append(GTK_MENU_SHELL(menu), gtk_separator_menu_item_new());
  add(menu, text_of(args, "exit"), G_CALLBACK(on_exit));
  gtk_widget_show_all(menu);
  app_indicator_set_menu(indicator, GTK_MENU(menu));  // the old menu goes away with its last owner
}

void notify(FlValue* args) {
  if (gtk_widget_get_visible(GTK_WIDGET(window)) && gtk_window_is_active(window)) return;  // it is in the window
  g_autoptr(GNotification) message = g_notification_new(text_of(args, "title"));
  g_notification_set_body(message, text_of(args, "text"));
  g_application_send_notification(G_APPLICATION(app), "state", message);
}

void on_call(FlMethodChannel*, FlMethodCall* call, gpointer) {
  const gchar* name = fl_method_call_get_name(call);
  FlValue* args = fl_method_call_get_args(call);
  if (g_strcmp0(name, "tray") == 0) {
    show(args);
  } else if (g_strcmp0(name, "notify") == 0) {
    notify(args);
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
