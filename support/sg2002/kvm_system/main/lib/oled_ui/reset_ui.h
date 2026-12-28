#ifndef RESET_UI_H_
#define RESET_UI_H_

// The page that shows what kvm_reset_password() did. It covers all others until a
// button press or RESET_PAGE_TIMEOUT closes it.

bool kvm_reset_ui_dismiss(void);	// Key thread: true if the page took the press
bool kvm_reset_ui_disp(void);	// OLED thread: true while the page has the screen

#endif // RESET_UI_H_
