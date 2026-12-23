#ifndef RUNNER_TRAY_H_
#define RUNNER_TRAY_H_

#include <flutter_linux/flutter_linux.h>
#include <gtk/gtk.h>

// The icon in the panel of the desktop, and everything else that lib/native.dart asks the window for.
void tray_connect(GtkApplication* app, GtkWindow* window, FlView* view);

// False where the desktop does not show such icons: the window must not hide there.
bool tray_is_shown();

// Passes a vpnhub:// link to the Dart part.
void tray_open_link(const char* link);

#endif  // RUNNER_TRAY_H_
