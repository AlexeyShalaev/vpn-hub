#include "flutter_window.h"

#include <cstdlib>
#include <optional>
#include <sstream>

#include "flutter/generated_plugin_registrant.h"
#include "resource.h"
#include "toast.h"

namespace {

constexpr UINT kIconMessage = WM_APP + 1, kToastMessage = WM_APP + 2;
constexpr int kHotkey = 1;

template <typename T>
const T* Find(const flutter::EncodableMap& map, const char* key) {
  const auto found = map.find(flutter::EncodableValue(key));
  return found == map.end() ? nullptr : std::get_if<T>(&found->second);
}

std::string Name(const flutter::EncodableMap& map, const char* key) {
  const auto* text = Find<std::string>(map, key);
  return text ? *text : "";
}

std::wstring Text(const flutter::EncodableMap& map, const char* key) {
  const std::string text = Name(map, key);
  if (text.empty()) {
    return L"";
  }
  const int size = static_cast<int>(text.size());
  std::wstring wide(::MultiByteToWideChar(CP_UTF8, 0, text.data(), size, nullptr, 0), 0);
  ::MultiByteToWideChar(CP_UTF8, 0, text.data(), size, wide.data(),
                        static_cast<int>(wide.size()));
  return wide;
}

// The lines of a menu or the buttons of a message.
std::vector<MenuLine> Lines(const flutter::EncodableMap& map, const char* key) {
  std::vector<MenuLine> lines;
  if (const auto* list = Find<flutter::EncodableList>(map, key)) {
    for (const auto& value : *list) {
      const auto& line = std::get<flutter::EncodableMap>(value);
      const bool* tick = Find<bool>(line, "tick");
      lines.push_back({Text(line, "title"), Text(line, "hint"), Name(line, "do"), tick && *tick});
    }
  }
  return lines;
}

}  // namespace

FlutterWindow::FlutterWindow(const flutter::DartProject& project, bool hidden)
    : project_(project), hidden_(hidden) {}

FlutterWindow::~FlutterWindow() {}

bool FlutterWindow::OnCreate() {
  if (!Win32Window::OnCreate()) {
    return false;
  }

  RECT frame = GetClientArea();

  // The size here must match the window dimensions to avoid unnecessary surface
  // creation / destruction in the startup path.
  flutter_controller_ = std::make_unique<flutter::FlutterViewController>(
      frame.right - frame.left, frame.bottom - frame.top, project_);
  // Ensure that basic setup of the controller was successful.
  if (!flutter_controller_->engine() || !flutter_controller_->view()) {
    return false;
  }
  RegisterPlugins(flutter_controller_->engine());
  channel_ = std::make_unique<flutter::MethodChannel<flutter::EncodableValue>>(
      flutter_controller_->engine()->messenger(), "vpnhub",
      &flutter::StandardMethodCodec::GetInstance());
  channel_->SetMethodCallHandler(
      [this](const auto& call, auto result) { Handle(call, *result); });
  taskbar_created_ = ::RegisterWindowMessage(L"TaskbarCreated");
  SetChildContent(flutter_controller_->view()->GetNativeWindow());

  flutter_controller_->engine()->SetNextFrameCallback([&]() {
    if (!hidden_) {
      this->Show();
    }
  });

  // Flutter can complete the first frame before the "show window" callback is
  // registered. The following call ensures a frame is pending to ensure the
  // window is shown. It is a no-op if the first frame hasn't completed yet.
  flutter_controller_->ForceRedraw();

  return true;
}

void FlutterWindow::Handle(
    const flutter::MethodCall<flutter::EncodableValue>& call,
    flutter::MethodResult<flutter::EncodableValue>& result) {
  const auto* args =
      call.arguments() ? std::get_if<flutter::EncodableMap>(call.arguments()) : nullptr;
  if (call.method_name() == "look") {
    // Flutter can miss that a window without a successor has lost the focus
    const HWND window = GetHandle();
    const HWND front = ::GetForegroundWindow();
    const bool seen = ::IsWindowVisible(window) && !::IsIconic(window);
    const bool used = front && ::GetAncestor(front, GA_ROOTOWNER) == window;
    result.Success(flutter::EncodableValue(
        std::string(!seen ? "hidden" : used ? "resumed" : "inactive")));
  } else if (call.method_name() == "show") {
    Open();
    result.Success();
  } else if (call.method_name() == "hotkey") {
    result.Success(flutter::EncodableValue(
        TakeHotkey(std::get<std::string>(*call.arguments())) ? "yes" : "taken"));
  } else if (!args) {
    result.NotImplemented();
  } else if (call.method_name() == "tray") {
    menu_ = Lines(*args, "menu");
    home_ = !Text(*args, "home").empty();
    const std::wstring look = Text(*args, "look");
    const int id = look == L"on"        ? IDI_TRAY_ON
                   : look == L"trouble" ? IDI_TRAY_TROUBLE
                                        : IDI_TRAY_OFF;
    icon_.cbSize = sizeof(icon_);
    icon_.hWnd = GetHandle();
    icon_.uID = 1;
    icon_.uFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP | NIF_SHOWTIP;
    icon_.uCallbackMessage = kIconMessage;
    icon_.hIcon = static_cast<HICON>(::LoadImage(
        ::GetModuleHandle(nullptr), MAKEINTRESOURCE(id), IMAGE_ICON,
        ::GetSystemMetrics(SM_CXSMICON), ::GetSystemMetrics(SM_CYSMICON),
        LR_SHARED));
    ::wcsncpy_s(icon_.szTip, Text(*args, "tip").c_str(), _TRUNCATE);
    AddIcon();
    result.Success();
  } else if (call.method_name() == "notify") {
    // somebody who looks at the window sees it there
    const HWND window = GetHandle();
    if (::IsWindowVisible(window) && ::GetForegroundWindow() == window) {
      return result.Success();
    }
    buttons_ = Lines(*args, "buttons");
    const auto chosen = [window](size_t button) {  // on another thread
      ::PostMessage(window, kToastMessage, button, 0);
    };
    if (!ShowToast(Text(*args, "title"), Text(*args, "text"), buttons_,
                   !Name(*args, "brief").empty(), chosen) && added_) {
      NOTIFYICONDATA message = icon_;
      message.uFlags = NIF_INFO;
      message.dwInfoFlags = NIIF_WARNING | NIIF_RESPECT_QUIET_TIME;
      ::wcsncpy_s(message.szInfoTitle, Text(*args, "title").c_str(), _TRUNCATE);
      ::wcsncpy_s(message.szInfo, Text(*args, "text").c_str(), _TRUNCATE);
      ::Shell_NotifyIcon(NIM_MODIFY, &message);
    }
    result.Success();
  } else {
    result.NotImplemented();
  }
}

void FlutterWindow::AddIcon() {
  if (added_ && ::Shell_NotifyIcon(NIM_MODIFY, &icon_)) {
    return;
  }
  // it fails while the taskbar is still starting, which then sends a message
  added_ = ::Shell_NotifyIcon(NIM_ADD, &icon_);
  if (added_) {
    icon_.uVersion = NOTIFYICON_VERSION_4;
    ::Shell_NotifyIcon(NIM_SETVERSION, &icon_);
  }
}

bool FlutterWindow::TakeHotkey(const std::string& keys) {
  ::UnregisterHotKey(GetHandle(), kHotkey);
  if (keys.empty()) {
    return true;
  }
  UINT helpers = MOD_NOREPEAT, key = 0;
  std::istringstream parts(keys);
  for (std::string part; std::getline(parts, part, '+');) {
    if (part == "ctrl") {
      helpers |= MOD_CONTROL;
    } else if (part == "alt") {
      helpers |= MOD_ALT;
    } else if (part == "shift") {
      helpers |= MOD_SHIFT;
    } else if (part == "meta") {
      helpers |= MOD_WIN;
    } else if (part.size() == 1) {
      key = ::toupper(part[0]);  // letters and digits are their own codes
    } else {
      key = VK_F1 + ::atoi(part.c_str() + 1) - 1;
    }
  }
  return ::RegisterHotKey(GetHandle(), kHotkey, helpers, key);
}

void FlutterWindow::Do(const std::string& what) {
  if (what == "open") {
    Open();
  } else if (what == "exit") {
    Destroy();
  } else if (channel_) {
    channel_->InvokeMethod("do", std::make_unique<flutter::EncodableValue>(what));
  }
}

void FlutterWindow::ShowMenu() {
  const std::vector<MenuLine> lines = menu_;  // the VPN may change them while the menu is open
  HMENU menu = ::CreatePopupMenu();
  for (size_t i = 0; i < lines.size(); i++) {
    const MenuLine& line = lines[i];
    std::wstring text;
    for (const wchar_t sign : line.title) {
      text += sign == L'&' ? L"&&" : std::wstring(1, sign);  // one alone underlines the next letter
    }
    if (!line.hint.empty()) {
      text += L"\t" + line.hint;
    }
    ::AppendMenu(menu,
                 (text.empty() ? MF_SEPARATOR : MF_STRING) |
                     (line.does.empty() ? MF_GRAYED : 0) | (line.tick ? MF_CHECKED : 0),
                 i + 1, text.c_str());
  }
  POINT mouse;
  ::GetCursorPos(&mouse);
  ::SetForegroundWindow(GetHandle());  // or a click elsewhere leaves it open
  const int chosen = ::TrackPopupMenu(
      menu, TPM_RETURNCMD | TPM_NONOTIFY | TPM_RIGHTBUTTON | TPM_BOTTOMALIGN,
      mouse.x, mouse.y, 0, GetHandle(), nullptr);
  ::DestroyMenu(menu);
  if (chosen > 0) {
    Do(lines[chosen - 1].does);
  }
}

void FlutterWindow::Clicked() {
  const HWND window = GetHandle();
  if (::GetTickCount64() - put_away_ < 500) {
    return;  // it was put away by this very click
  }
  if (::IsWindowVisible(window) && ::GetForegroundWindow() == window) {
    ::ShowWindow(window, SW_HIDE);
    return;
  }
  const bool seen = ::IsWindowVisible(window);
  Open();
  from_icon_ = !seen;
}

void FlutterWindow::Open() {
  hidden_ = false;
  from_icon_ = false;
  ::ShowWindow(GetHandle(), ::IsIconic(GetHandle()) ? SW_RESTORE : SW_SHOW);
  if (!::SetForegroundWindow(GetHandle())) {
    // Windows did not give it the keyboard, then it is at least above the others
    for (const HWND place : {HWND_TOPMOST, HWND_NOTOPMOST}) {
      ::SetWindowPos(GetHandle(), place, 0, 0, 0, 0, SWP_NOMOVE | SWP_NOSIZE | SWP_NOACTIVATE);
    }
  }
}

void FlutterWindow::OnDestroy() {
  if (added_) {
    ::Shell_NotifyIcon(NIM_DELETE, &icon_);
    added_ = false;
  }
  channel_ = nullptr;
  if (flutter_controller_) {
    flutter_controller_ = nullptr;
  }

  Win32Window::OnDestroy();
}

LRESULT
FlutterWindow::MessageHandler(HWND hwnd, UINT const message,
                              WPARAM const wparam,
                              LPARAM const lparam) noexcept {
  if (message == WM_CLOSE && added_) {
    ::ShowWindow(hwnd, SW_HIDE);  // it stays next to the clock
    return 0;
  }

  // Give Flutter, including plugins, an opportunity to handle window messages.
  if (flutter_controller_) {
    std::optional<LRESULT> result =
        flutter_controller_->HandleTopLevelWindowProc(hwnd, message, wparam,
                                                      lparam);
    if (result) {
      return *result;
    }
  }

  if (taskbar_created_ && message == taskbar_created_ && icon_.cbSize) {
    added_ = false;  // the taskbar was started again
    AddIcon();
    return 0;
  }

  switch (message) {
    case kIconMessage:
      if (LOWORD(lparam) == NIN_SELECT) {
        Clicked();
      } else if (LOWORD(lparam) == NIN_KEYSELECT ||
                 LOWORD(lparam) == NIN_BALLOONUSERCLICK) {
        Open();
      } else if (LOWORD(lparam) == WM_CONTEXTMENU) {
        ShowMenu();
      }
      return 0;
    case kToastMessage:
      Do(wparam < buttons_.size() ? buttons_[wparam].does : "open");
      return 0;
    case WM_HOTKEY:
      Do("hotkey");
      return 0;
    case WM_ACTIVATE:
      // The other screens may wait for a file or a copied text.
      if (LOWORD(wparam) == WA_INACTIVE && from_icon_ && home_ && added_ &&
          ::IsWindowVisible(hwnd)) {
        put_away_ = ::GetTickCount64();
        ::ShowWindow(hwnd, SW_HIDE);
        return 0;
      }
      break;
    case WM_ENDSESSION:
      if (wparam) {  // the end of the session, or an update of the program
        Destroy();
      }
      return 0;
    case WM_COPYDATA: {
      const auto* data = reinterpret_cast<const COPYDATASTRUCT*>(lparam);
      if (data->dwData == kOpenMessage) {
        Open();
        return TRUE;
      }
      if (channel_ && data->dwData == kLinkMessage && data->lpData &&
          data->cbData < 4096) {
        channel_->InvokeMethod(
            "link", std::make_unique<flutter::EncodableValue>(std::string(
                        static_cast<const char*>(data->lpData), data->cbData)));
        return TRUE;
      }
      return FALSE;
    }
    case WM_GETMINMAXINFO: {
      const double scale = ::GetDpiForWindow(hwnd) / 96.0;
      auto* limits = reinterpret_cast<MINMAXINFO*>(lparam);
      limits->ptMinTrackSize.x = static_cast<LONG>(336 * scale);
      limits->ptMinTrackSize.y = static_cast<LONG>(480 * scale);
      return 0;
    }
    case WM_FONTCHANGE:
      flutter_controller_->engine()->ReloadSystemFonts();
      break;
  }

  return Win32Window::MessageHandler(hwnd, message, wparam, lparam);
}
