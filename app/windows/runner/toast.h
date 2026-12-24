#ifndef RUNNER_TOAST_H_
#define RUNNER_TOAST_H_

#include <functional>
#include <string>
#include <vector>

#include "menu_line.h"

// Shows a message of Windows with buttons. A click calls |chosen| on another
// thread with the number of the button, or with their count for the message
// itself. A |brief| message does not stay in the list of messages. False when
// Windows has no such messages.
bool ShowToast(const std::wstring& title, const std::wstring& text,
               const std::vector<MenuLine>& buttons, bool brief,
               std::function<void(size_t)> chosen);

#endif  // RUNNER_TOAST_H_
