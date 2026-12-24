#include "toast.h"

#include <winrt/Windows.Data.Xml.Dom.h>
#include <winrt/Windows.Foundation.h>
#include <winrt/Windows.UI.Notifications.h>

#include <chrono>
#include <cstdlib>

using namespace winrt::Windows::Data::Xml::Dom;
using namespace winrt::Windows::UI::Notifications;

// The setup tells Windows the name and the picture for this, see setup.iss.
constexpr wchar_t kSender[] = L"VPNHub.Messages";

bool ShowToast(const std::wstring& title, const std::wstring& text,
               const std::vector<MenuLine>& buttons, bool brief,
               std::function<void(size_t)> chosen) {
  // a click comes back only while the message exists here
  static ToastNotification shown{nullptr};
  try {
    XmlDocument page;
    page.LoadXml(
        L"<toast><visual><binding template='ToastGeneric'>"
        L"<text/><text/></binding></visual><actions/><audio silent='true'/></toast>");
    const auto texts = page.GetElementsByTagName(L"text");
    texts.Item(0).InnerText(title);
    texts.Item(1).InnerText(text);
    for (size_t i = 0; i < buttons.size(); i++) {
      const auto action = page.CreateElement(L"action");
      action.SetAttribute(L"content", buttons[i].title);
      action.SetAttribute(L"arguments", winrt::to_hstring(i));
      page.GetElementsByTagName(L"actions").Item(0).AppendChild(action);
    }
    ToastNotification toast(page);
    toast.Tag(L"state");  // the next one takes its place
    if (brief) {
      toast.ExpirationTime(winrt::clock::now() + std::chrono::seconds(10));
    }
    toast.Activated([chosen, count = buttons.size()](const auto&, const auto& args) {
      const auto button = args.template as<ToastActivatedEventArgs>().Arguments();
      chosen(button.empty() ? count : ::_wtoi(button.c_str()));
    });
    ToastNotificationManager::CreateToastNotifier(kSender).Show(toast);
    shown = toast;
    return true;
  } catch (const winrt::hresult_error&) {
    return false;
  }
}
