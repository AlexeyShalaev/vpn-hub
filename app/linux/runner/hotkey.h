#ifndef RUNNER_HOTKEY_H_
#define RUNNER_HOTKEY_H_

#include <string>

// Takes the keys, like "ctrl+alt+v", for this program everywhere and gives the former ones back. The answer is "yes",
// "taken" when another program has them, or "no" under Wayland, where a program cannot ask for them.
const char* hotkey_take(const std::string& keys, void (*pressed)());

#endif  // RUNNER_HOTKEY_H_
