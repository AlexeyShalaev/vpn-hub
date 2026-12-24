#ifndef RUNNER_FLUTTER_WINDOW_H_
#define RUNNER_FLUTTER_WINDOW_H_

#include <flutter/dart_project.h>
#include <flutter/flutter_view_controller.h>
#include <flutter/method_channel.h>
#include <flutter/standard_method_codec.h>
#include <shellapi.h>

#include <memory>
#include <string>
#include <vector>

#include "menu_line.h"
#include "win32_window.h"

// Marks a pairing link in WM_COPYDATA, sent by a second copy of the app.
constexpr ULONG_PTR kLinkMessage = 0x56504e48;
// Asks for the window itself, which may be hidden.
constexpr ULONG_PTR kOpenMessage = 0x56504e49;

// A window that does nothing but host a Flutter view.
class FlutterWindow : public Win32Window {
 public:
  // Creates a new FlutterWindow hosting a Flutter view running |project|. A
  // |hidden| one starts as an icon next to the clock.
  FlutterWindow(const flutter::DartProject& project, bool hidden);
  virtual ~FlutterWindow();

 protected:
  // Win32Window:
  bool OnCreate() override;
  void OnDestroy() override;
  LRESULT MessageHandler(HWND window, UINT const message, WPARAM const wparam,
                         LPARAM const lparam) noexcept override;

 private:
  // Answers what the Dart part asks for, see lib/native.dart.
  void Handle(const flutter::MethodCall<flutter::EncodableValue>& call,
              flutter::MethodResult<flutter::EncodableValue>& result);
  void AddIcon();
  // Does what a line of the menu or a button of a message stands for. Most of it is in lib/main.dart.
  void Do(const std::string& what);
  // Takes the keys, like "ctrl+alt+v", for this program everywhere. False when another one has them.
  bool TakeHotkey(const std::string& keys);
  void ShowMenu();
  void Open();
  // The icon was clicked: shows the window or puts it away.
  void Clicked();

  // The project to run.
  flutter::DartProject project_;

  // The Flutter instance hosted by this window.
  std::unique_ptr<flutter::FlutterViewController> flutter_controller_;

  std::unique_ptr<flutter::MethodChannel<flutter::EncodableValue>> channel_;

  bool hidden_;
  // The icon next to the clock. It has no size until the Dart part has told
  // what to show; without it the cross closes the program.
  NOTIFYICONDATA icon_ = {};
  bool added_ = false;
  UINT taskbar_created_ = 0;
  std::vector<MenuLine> menu_, buttons_;
  // The window was opened by a click on the icon, so a click anywhere else puts
  // it away again, unless it shows more than its main screen.
  bool from_icon_ = false, home_ = false;
  ULONGLONG put_away_ = 0;
};

#endif  // RUNNER_FLUTTER_WINDOW_H_
