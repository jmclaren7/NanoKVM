#include "reset_ui.h"
#include "config.h"
#include "password_reset.h"

#include <mutex>

using namespace maix;

extern kvm_sys_state_t kvm_sys_state;

#define RESET_DRAW_TIMEOUT	10000	// ms for the OLED thread to draw a page
#define RESET_PAGE_MIN_TIME	3000	// Presses made during the reset arrive after it
#define RESET_PAGE_TIMEOUT	600000

typedef enum {
	RESET_PAGE_NONE,
	RESET_PAGE_BUSY,
	RESET_PAGE_PASSWORD,
	RESET_PAGE_DEFAULT,
	RESET_PAGE_FAILED,
} reset_page_t;

typedef struct {
	reset_page_t type = RESET_PAGE_NONE;
	char password[RESET_PASSWORD_LENGTH + 1] = {0};
	bool warning = false;	// The web login was reset, but not every other access
	uint32_t id = 0;
	bool drawn = false;		// and the panel answered after the last byte
	uint64_t drawn_time = 0;
} reset_page_state_t;

// Set by the key thread, drawn by the OLED thread. The mutex is not held while
// drawing, because every write to a dead bus can wait for a timeout.
static std::mutex page_mutex;
static reset_page_state_t page_state;

static void set_page(reset_page_t type, const char* password = "", bool warning = false)
{
	explicit_bzero(page_state.password, sizeof(page_state.password));
	snprintf(page_state.password, sizeof(page_state.password), "%s", password);
	page_state.type = type;
	page_state.warning = warning;
	page_state.drawn = false;
	page_state.id++;
}

// Returns once the page is on the screen. Without that the page is dropped.
static bool show_page(reset_page_t type, const char* password = "", bool warning = false)
{
	{
		std::lock_guard<std::mutex> lock(page_mutex);
		set_page(type, password, warning);
	}
	const uint64_t start = time::ticks_ms();
	while(time::ticks_ms() - start < RESET_DRAW_TIMEOUT){
		time::sleep_ms(100);
		std::lock_guard<std::mutex> lock(page_mutex);
		if(page_state.drawn) return true;
	}
	std::lock_guard<std::mutex> lock(page_mutex);
	set_page(RESET_PAGE_NONE);
	return false;
}

// 21 characters of the 6x8 font fill the wider screen.
static void draw_text(uint8_t y, const char* text, uint8_t size, int length = 21)
{
	char line[22];
	snprintf(line, sizeof(line), "%.*s", length, text);
	OLED_ShowString(0, y, line, size);
	explicit_bzero(line, sizeof(line));
}

static void draw_page(const reset_page_state_t& page)
{
	const bool small = kvm_hw_ver == 2;	// 64x32 instead of 128x64
	OLED_Clear();
	switch(page.type){
		case RESET_PAGE_NONE:
			break;
		case RESET_PAGE_BUSY:
			draw_text(1, "Password", 8);
			draw_text(2, "reset...", 8);
			break;
		case RESET_PAGE_PASSWORD:
		{
			const int half = 10;	// "xxxx-xxxx-" fills the small screen
			const uint8_t size = small ? 8 : 16;
			draw_text(0, "User admin", 8);
			if(!small) draw_text(1, "Password:", 8);
			draw_text(small ? 1 : 2, page.password, size, half);
			draw_text(small ? 2 : 4, page.password + half, size);
			break;
		}
		case RESET_PAGE_DEFAULT:
			draw_text(0, "User admin", 8);
			draw_text(1, "Pass admin", 8);
			break;
		case RESET_PAGE_FAILED:
			draw_text(1, "Password", 8);
			draw_text(2, "not reset", 8);
			break;
	}
	if(page.warning){
		if(small) draw_text(3, "RESET INCOMPLETE", 4);
		else draw_text(6, "Reset not complete!", 8);
	}
	if(page.type != RESET_PAGE_BUSY && !(small && page.warning)){
		// The 4x8 font has no lowercase letters
		if(small) draw_text(3, "PRESS TO CLOSE", 4);
		else draw_text(7, "Press button to close", 8);
	}
}

bool kvm_reset_ui_disp(void)
{
	reset_page_state_t page;
	{
		std::lock_guard<std::mutex> lock(page_mutex);
		if(page_state.drawn && page_state.type != RESET_PAGE_BUSY &&
		   time::ticks_ms() - page_state.drawn_time >= RESET_PAGE_TIMEOUT) set_page(RESET_PAGE_NONE);
		if(page_state.type == RESET_PAGE_NONE) return false;
		if(page_state.drawn) return true;
		page = page_state;
	}

	if(oled_responds()){
		draw_page(page);
		const bool drawn = oled_responds();
		std::lock_guard<std::mutex> lock(page_mutex);
		if(page_state.id == page.id){
			page_state.drawn = drawn;
			page_state.drawn_time = time::ticks_ms();
		}
	}
	explicit_bzero(page.password, sizeof(page.password));
	return true;
}

bool kvm_reset_ui_dismiss(void)
{
	std::lock_guard<std::mutex> lock(page_mutex);
	if(page_state.type == RESET_PAGE_NONE) return false;
	if(time::ticks_ms() - page_state.drawn_time >= RESET_PAGE_MIN_TIME) set_page(RESET_PAGE_NONE);
	return true;
}

// Runs in the key thread. Returns 0 if the owner can log in with the result.
uint8_t kvm_reset_password(void)
{
	// The random password is for a screen that has just proved to work. When it
	// cannot be set or shown, fall back to the login everybody can look up.
	const bool has_screen = OLED_state && kvm_sys_state.oled_thread_running == 1 &&
		show_page(RESET_PAGE_BUSY);
	char password[RESET_PASSWORD_LENGTH + 1] = {0};
	bool readable = false;
	if(has_screen && generate_reset_password(password)){
		const reset_result_t result = reset_to_password(password);
		readable = result.web_login &&
			show_page(RESET_PAGE_PASSWORD, password, !result.other_access);
	}
	explicit_bzero(password, sizeof(password));
	if(readable) return 0;

	const reset_result_t result = reset_to_default_login();
	if(has_screen) show_page(result.web_login ? RESET_PAGE_DEFAULT : RESET_PAGE_FAILED, "", !result.other_access);
	return result.web_login ? 0 : 1;
}
