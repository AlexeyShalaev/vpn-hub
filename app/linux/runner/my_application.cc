#include "my_application.h"

#include <flutter_linux/flutter_linux.h>

#include "flutter/generated_plugin_registrant.h"
#include "tray.h"

struct _MyApplication {
  GtkApplication parent_instance;
  GtkWindow* window;
  gboolean hidden;  // started together with the computer: only the icon in the panel
};

G_DEFINE_TYPE(MyApplication, my_application, GTK_TYPE_APPLICATION)

static void first_frame_cb(MyApplication* self, FlView* view) {
  if (!self->hidden) gtk_window_present(self->window);
}

static gboolean closed_cb(GtkWidget* window, GdkEvent* event, gpointer data) {
  if (!tray_is_shown()) return FALSE;  // the app ends, the service keeps the VPN
  gtk_widget_hide(window);
  return TRUE;
}

static void make_window(MyApplication* self, char** arguments) {
  self->window = GTK_WINDOW(gtk_application_window_new(GTK_APPLICATION(self)));
  gtk_window_set_title(self->window, "VPN Hub");
  gtk_window_set_icon_name(self->window, APPLICATION_ID);
  g_signal_connect(self->window, "delete-event", G_CALLBACK(closed_cb), nullptr);

  // the size of a large phone
  GdkRectangle screen = {0, 0, 1280, 900};
  GdkMonitor* monitor = gdk_display_get_monitor(gdk_display_get_default(), 0);
  if (monitor != nullptr) gdk_monitor_get_workarea(monitor, &screen);
  gtk_window_set_default_size(self->window, 440, MIN(820, MAX(560, screen.height - 60)));
  GdkGeometry smallest = {};
  smallest.min_width = 360;
  smallest.min_height = 560;
  gtk_window_set_geometry_hints(self->window, nullptr, &smallest, GDK_HINT_MIN_SIZE);

  g_autoptr(FlDartProject) project = fl_dart_project_new();
  fl_dart_project_set_dart_entrypoint_arguments(project, arguments);
  FlView* view = fl_view_new(project);
  gtk_widget_show(GTK_WIDGET(view));
  gtk_container_add(GTK_CONTAINER(self->window), GTK_WIDGET(view));

  // The window is shown when there is something in it. The Dart part starts as soon as the view is realized.
  g_signal_connect_swapped(view, "first-frame", G_CALLBACK(first_frame_cb), self);
  gtk_widget_realize(GTK_WIDGET(view));
  fl_register_plugins(FL_PLUGIN_REGISTRY(view));
  tray_connect(GTK_APPLICATION(self), self->window, view);
  gtk_widget_grab_focus(GTK_WIDGET(view));
}

static void open_window(MyApplication* self) {
  self->hidden = FALSE;
  gtk_window_present(self->window);
}

// Implements GApplication::activate: a notification was clicked.
static void my_application_activate(GApplication* application) {
  MyApplication* self = MY_APPLICATION(application);
  if (self->window != nullptr) open_window(self);
}

// Implements GApplication::command_line. A second start of the program comes here too, in the first one.
static int my_application_command_line(GApplication* application, GApplicationCommandLine* line) {
  MyApplication* self = MY_APPLICATION(application);
  g_auto(GStrv) arguments = g_application_command_line_get_arguments(line, nullptr);
  char** own = arguments[0] != nullptr ? arguments + 1 : arguments;  // without the name of the program
  if (self->window == nullptr) {
    self->hidden = g_strv_contains(own, "--tray");
    make_window(self, own);
    return 0;
  }
  for (char** one = own; *one != nullptr; one++) {
    if (g_str_has_prefix(*one, "vpnhub://")) tray_open_link(*one);
  }
  open_window(self);
  return 0;
}

static void my_application_class_init(MyApplicationClass* klass) {
  G_APPLICATION_CLASS(klass)->activate = my_application_activate;
  G_APPLICATION_CLASS(klass)->command_line = my_application_command_line;
}

static void my_application_init(MyApplication* self) {}

MyApplication* my_application_new() {
  // the desktop finds the .desktop file of a running program by this name
  g_set_prgname(APPLICATION_ID);
  return MY_APPLICATION(g_object_new(my_application_get_type(), "application-id", APPLICATION_ID, "flags",
                                     G_APPLICATION_HANDLES_COMMAND_LINE, nullptr));
}
