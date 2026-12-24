#include "flutter_window.h"

#include <optional>

#include "flutter/generated_plugin_registrant.h"
#include "resource.h"

namespace {

constexpr UINT kIconMessage = WM_APP + 1;
constexpr UINT kOpen = 1, kToggle = 2, kExit = 3;

std::wstring Text(const flutter::EncodableMap& map, const char* key) {
  const auto found = map.find(flutter::EncodableValue(key));
  if (found == map.end()) {
    return L"";
  }
  const auto* text = std::get_if<std::string>(&found->second);
  if (!text || text->empty()) {
    return L"";
  }
  const int size = static_cast<int>(text->size());
  std::wstring wide(::MultiByteToWideChar(CP_UTF8, 0, text->data(), size, nullptr, 0), 0);
  ::MultiByteToWideChar(CP_UTF8, 0, text->data(), size, wide.data(),
                        static_cast<int>(wide.size()));
  return wide;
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
  } else if (!args) {
    result.NotImplemented();
  } else if (call.method_name() == "tray") {
    open_ = Text(*args, "open");
    toggle_ = Text(*args, "toggle");
    exit_ = Text(*args, "exit");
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
    if (added_ && !(::IsWindowVisible(GetHandle()) &&
                    ::GetForegroundWindow() == GetHandle())) {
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

void FlutterWindow::ShowMenu() {
  HMENU menu = ::CreatePopupMenu();
  ::AppendMenu(menu, MF_STRING, kOpen, open_.c_str());
  if (!toggle_.empty()) {
    ::AppendMenu(menu, MF_STRING, kToggle, toggle_.c_str());
  }
  ::AppendMenu(menu, MF_SEPARATOR, 0, nullptr);
  ::AppendMenu(menu, MF_STRING, kExit, exit_.c_str());
  ::SetMenuDefaultItem(menu, kOpen, FALSE);
  POINT mouse;
  ::GetCursorPos(&mouse);
  ::SetForegroundWindow(GetHandle());  // or a click elsewhere leaves it open
  const int chosen = ::TrackPopupMenu(
      menu, TPM_RETURNCMD | TPM_NONOTIFY | TPM_RIGHTBUTTON | TPM_BOTTOMALIGN,
      mouse.x, mouse.y, 0, GetHandle(), nullptr);
  ::DestroyMenu(menu);
  if (chosen == kOpen) {
    Open();
  } else if (chosen == kToggle && channel_) {
    channel_->InvokeMethod("toggle", nullptr);
  } else if (chosen == kExit) {
    Destroy();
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
  ::SetForegroundWindow(GetHandle());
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
