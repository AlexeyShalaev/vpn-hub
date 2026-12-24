#include "hotkey.h"

#include <X11/Xlib.h>
#include <X11/keysym.h>
#include <gdk/gdkx.h>

#include <cstdlib>
#include <sstream>

namespace {

KeyCode key = 0;
unsigned helpers = 0;
bool held = false;  // a key that stays down is pressed again and again
void (*on_press)() = nullptr;

// Caps Lock, Num Lock and the second language of the keyboard count as pressed keys too.
constexpr unsigned kOthers[] = {LockMask, Mod2Mask, Mod5Mask};

void for_all(void (*act)(Display* display, unsigned mask)) {
  Display* display = GDK_DISPLAY_XDISPLAY(gdk_display_get_default());
  for (unsigned some = 0; some < 8; some++) {
    unsigned mask = helpers;
    for (unsigned i = 0; i < 3; i++) {
      if (some & 1u << i) mask |= kOthers[i];
    }
    act(display, mask);
  }
}

void give_back() {
  if (key == 0) return;
  for_all([](Display* display, unsigned mask) { XUngrabKey(display, key, mask, DefaultRootWindow(display)); });
  key = 0;
  held = false;
}

GdkFilterReturn on_event(GdkXEvent* raw, GdkEvent*, gpointer) {
  const XEvent* event = static_cast<XEvent*>(raw);
  if ((event->type != KeyPress && event->type != KeyRelease) || key == 0 || event->xkey.keycode != key) {
    return GDK_FILTER_CONTINUE;
  }
  if (event->type == KeyPress && !held) on_press();
  held = event->type == KeyPress;
  return GDK_FILTER_REMOVE;
}

}  // namespace

const char* hotkey_take(const std::string& keys, void (*pressed)()) {
  GdkDisplay* display = gdk_display_get_default();
  if (!GDK_IS_X11_DISPLAY(display) || g_getenv("WAYLAND_DISPLAY") != nullptr) return "no";
  if (on_press == nullptr) gdk_window_add_filter(gdk_get_default_root_window(), on_event, nullptr);
  on_press = pressed;
  give_back();
  if (keys.empty()) return "yes";

  helpers = 0;
  KeySym sign = NoSymbol;
  std::istringstream parts(keys);
  for (std::string part; std::getline(parts, part, '+');) {
    if (part == "ctrl") {
      helpers |= ControlMask;
    } else if (part == "alt") {
      helpers |= Mod1Mask;
    } else if (part == "shift") {
      helpers |= ShiftMask;
    } else if (part == "meta") {
      helpers |= Mod4Mask;
    } else if (part.size() == 1) {
      sign = static_cast<KeySym>(part[0]);  // letters and digits are their own codes
    } else {
      sign = XK_F1 + atoi(part.c_str() + 1) - 1;
    }
  }
  key = XKeysymToKeycode(GDK_DISPLAY_XDISPLAY(display), sign);
  if (key == 0) return "taken";
  gdk_x11_display_error_trap_push(display);
  for_all([](Display* x, unsigned mask) {
    XGrabKey(x, key, mask, DefaultRootWindow(x), False, GrabModeAsync, GrabModeAsync);
  });
  if (gdk_x11_display_error_trap_pop(display) == 0) return "yes";
  give_back();
  return "taken";
}
