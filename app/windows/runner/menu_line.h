#ifndef RUNNER_MENU_LINE_H_
#define RUNNER_MENU_LINE_H_

#include <string>

// A line of the menu or a button of a message, see lib/tray.dart.
struct MenuLine {
  std::wstring title, hint;
  std::string does;
  bool tick;
};

#endif  // RUNNER_MENU_LINE_H_
