#include <flutter/dart_project.h>
#include <flutter/flutter_view_controller.h>
#include <windows.h>

#include <algorithm>
#include <string>
#include <vector>

#include "flutter_window.h"
#include "utils.h"

namespace {

constexpr const wchar_t kTitle[] = L"VPN Hub";

bool Has(const std::vector<std::string>& arguments, const char* wanted) {
  return std::find(arguments.begin(), arguments.end(), wanted) !=
         arguments.end();
}

// Shows the window that is already open and hands over the link that the browser gave to this copy.
bool PassToOpenWindow(const std::vector<std::string>& arguments) {
  HWND open = ::FindWindow(L"FLUTTER_RUNNER_WIN32_WINDOW", kTitle);
  if (!open) {
    return false;
  }
  for (const std::string& argument : arguments) {
    if (argument.rfind("vpnhub://", 0) == 0) {
      COPYDATASTRUCT data = {};
      data.dwData = kLinkMessage;
      data.cbData = static_cast<DWORD>(argument.size());
      data.lpData = const_cast<char*>(argument.data());
      ::SendMessage(open, WM_COPYDATA, 0, reinterpret_cast<LPARAM>(&data));
    }
  }
  if (!Has(arguments, "--tray")) {
    ::AllowSetForegroundWindow(ASFW_ANY);  // only the copy just started may
    COPYDATASTRUCT data = {};
    data.dwData = kOpenMessage;
    ::SendMessage(open, WM_COPYDATA, 0, reinterpret_cast<LPARAM>(&data));
  }
  return true;
}

}  // namespace

int APIENTRY wWinMain(_In_ HINSTANCE instance, _In_opt_ HINSTANCE prev,
                      _In_ wchar_t *command_line, _In_ int show_command) {
  // Attach to console when present (e.g., 'flutter run') or create a
  // new console when running with a debugger.
  if (!::AttachConsole(ATTACH_PARENT_PROCESS) && ::IsDebuggerPresent()) {
    CreateAndAttachConsole();
  }

  std::vector<std::string> command_line_arguments =
      GetCommandLineArguments();
  ::CreateMutex(nullptr, FALSE, L"VPNHubWindow");
  if (::GetLastError() == ERROR_ALREADY_EXISTS &&
      PassToOpenWindow(command_line_arguments)) {
    return EXIT_SUCCESS;
  }

  // Initialize COM, so that it is available for use in the library and/or
  // plugins.
  ::CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);

  flutter::DartProject project(L"data");

  const bool hidden = Has(command_line_arguments, "--tray");
  project.set_dart_entrypoint_arguments(std::move(command_line_arguments));

  FlutterWindow window(project, hidden);
  // a small window at the clock; the numbers are scaled by the window itself
  RECT area = {};
  ::SystemParametersInfo(SPI_GETWORKAREA, 0, &area, 0);
  const double scale = ::GetDpiForSystem() / 96.0;
  const int screen_width = static_cast<int>((area.right - area.left) / scale);
  const int screen_height = static_cast<int>((area.bottom - area.top) / scale);
  const int width = 356;
  const int height = std::min(600, screen_height - 24);
  const int left = static_cast<int>(area.left / scale);
  const int top = static_cast<int>(area.top / scale);
  Win32Window::Point origin(std::max(0, left + screen_width - width - 12),
                            std::max(0, top + screen_height - height - 12));
  Win32Window::Size size(width, height);
  if (!window.Create(kTitle, origin, size)) {
    return EXIT_FAILURE;
  }
  window.SetQuitOnClose(true);

  ::MSG msg;
  while (::GetMessage(&msg, nullptr, 0, 0)) {
    ::TranslateMessage(&msg);
    ::DispatchMessage(&msg);
  }

  ::CoUninitialize();
  return EXIT_SUCCESS;
}
