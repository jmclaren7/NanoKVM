#include "system_ctrl.h"
#include "system_io.h"

using namespace maix;
using namespace maix::sys;

extern kvm_sys_state_t kvm_sys_state;
extern kvm_oled_state_t kvm_oled_state;

void gen_hostapd_conf(char* ap_ssid)
{
	char file_data[300] = {0};
	FILE * fp;
	sprintf(file_data, "ctrl_interface=/var/run/hostapd\nctrl_interface_group=0\nssid=NanoKVM\nhw_mode=g\nchannel=1\nbeacon_int=100\ndtim_period=2\nmax_num_sta=255\nrts_threshold=-1\nfragm_threshold=-1\nmacaddr_acl=0\nauth_algs=3\nwpa=2\nwpa_passphrase=%s\nieee80211n=1\n", ap_ssid);
	fp = fopen("/etc/hostapd.conf", "w");
	fwrite(file_data, sizeof(file_data) , 1, fp );
	fclose(fp);
}

void gen_udhcpd_conf()
{
	char file_data[300] = {0};
	FILE * fp;
	sprintf(file_data, "start 10.10.10.100\nend 10.10.10.200\ninterface wlan0\npidfile /var/run/udhcpd.wlan0.pid\nlease_file /var/lib/misc/udhcpd.wlan0.leases\noption subnet 255.255.255.0\noption lease 864000\n");
	fp = fopen("/etc/udhcpd.wlan0.conf", "w");
	fwrite(file_data, sizeof(file_data) , 1, fp );
	fclose(fp);
}

void gen_dnsmasq_conf()
{
	char file_data[300] = {0};
	FILE * fp;
	sprintf(file_data, "bind-interfaces\ninterface=wlan0\ndhcp-range=10.10.10.2,10.10.10.254\naddress=/#/10.0.0.1\n");
	fp = fopen("/etc/udhcpd.wlan0.conf", "w");
	fwrite(file_data, sizeof(file_data) , 1, fp );
	fclose(fp);
}

uint8_t sta_connect_ap(void)
{
	char RW_Data[10];
	read_command_line("hostapd_cli all sta | grep aid", RW_Data, sizeof(RW_Data));
	if(RW_Data[0] == 'a') return 1;
	else return 0;
}

uint8_t ssid_pass_ok(void)
{
	if(access("/kvmapp/kvm/wifi_try_connect", F_OK) == 0) return 1;
	else return 0;
}

uint8_t wifi_connected(void)
{
	char RW_Data[20] = {0};
	read_command_line("wpa_cli -i wlan0 status | grep \"wpa_state\"", RW_Data, sizeof(RW_Data));
	if(RW_Data[10] == 'S') return 0;
	else if(RW_Data[10] == 'C') return 1;
	else return 0;
}

void kvm_start_wifi_config_process(void)
{
	if(kvm_sys_state.wifi_config_process == -1){
		// printf("[kvmw]开始配置wifi\n");
		kvm_sys_state.wifi_config_process = 0;
		kvm_sys_state.sub_page = 0;
	}
}

void kvm_wifi_web_config_process()
{
	if(ssid_pass_ok()){
		system("rm /kvmapp/kvm/wifi_try_connect");
		system("/etc/init.d/S30wifi restart");
		kvm_sys_state.wifi_config_process = 3;
		// 尝试连接wifi
		if(kvm_sys_state.wifi_config_process == 3){
			// time::sleep_ms(WIFI_CONNECTION_DELAY);
			if(wifi_connected()){
				// 连上了
				kvm_sys_state.wifi_config_process = -1;
			} else {
				// 没连上
				kvm_sys_state.wifi_config_process = 0;
			}
		}
	}
}

// The key is the WPA2 passphrase of the setup access point and the login of the
// setup page. People also type it from the OLED, so it leaves out 0, 1, I and O,
// and it has no lower case because the small OLED font has none.
static bool generate_ap_key(char *key)
{
	static const char symbols[] = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789";
	static_assert(sizeof(symbols) - 1 == 32, "a random byte must map evenly to the symbols");
	uint8_t random[WIFI_AP_KEY_LEN];

	int fd = open("/dev/urandom", O_RDONLY | O_CLOEXEC);
	if(fd < 0) return false;
	const bool complete = read(fd, random, sizeof(random)) == (ssize_t)sizeof(random);
	close(fd);
	if(!complete) return false;

	for(int i = 0; i < WIFI_AP_KEY_LEN; i++) key[i] = symbols[random[i] % 32];
	key[WIFI_AP_KEY_LEN] = '\0';
	return true;
}

static bool save_ap_key(const char *key)
{
	int fd = open("/kvmapp/kvm/ap.pass", O_WRONLY | O_CREAT | O_TRUNC | O_CLOEXEC, 0600);
	if(fd < 0) return false;
	// The mode above only applies to a new file.
	bool saved = fchmod(fd, 0600) == 0 && write(fd, key, WIFI_AP_KEY_LEN) == WIFI_AP_KEY_LEN;
	if(close(fd) != 0) saved = false;
	return saved;
}

// Setup mode must not stay on after the owner walked away. This follows the flag
// that S30wifi sets while the access point is on, so it also ends setup mode that
// was left on by an earlier run of this program.
void kvm_wifi_setup_timeout(void)
{
	static time_t started = -1;
	struct timespec now;

	if(access("/tmp/wifiap", F_OK) != 0){
		started = -1;
		return;
	}
	// The wall clock can jump when the time is synchronized.
	clock_gettime(CLOCK_MONOTONIC, &now);
	if(started < 0) started = now.tv_sec;
	if(now.tv_sec - started < WIFI_SETUP_TIMEOUT_S) return;

	printf("[kvms]Wi-Fi setup timed out\n");
	system("/etc/init.d/S30wifi restart");
	started = -1;
	kvm_sys_state.wifi_config_process = -1;
	if(kvm_sys_state.page == 1){
		kvm_sys_state.page = 0;
		kvm_sys_state.sub_page = 0;
	}
}

void kvm_wifi_config_process()
{	
	switch(kvm_sys_state.wifi_config_process){
		case -1:
			// printf("[kvms]Not in the process of configuring WiFi\n");
			break;
		case 0: // 启动wifi
			if(!generate_ap_key(kvm_sys_state.wifi_ap_pass) || !save_ap_key(kvm_sys_state.wifi_ap_pass)){
				printf("[kvms]failed to create the Wi-Fi setup key\n");
				kvm_sys_state.wifi_config_process = -1;
				kvm_sys_state.page = 0;
				kvm_sys_state.sub_page = 0;
				break;
			}
			system("echo NanoKVM > /kvmapp/kvm/ap.ssid");
			system("/etc/init.d/S30wifi ap");

			kvm_sys_state.wifi_config_process = 1;
			kvm_sys_state.sub_page = 1;
			break;
		case 1: // 等待设备连接
			if(sta_connect_ap()){
				kvm_sys_state.wifi_config_process = 2;
				kvm_sys_state.sub_page = 3;
			}
			break;
		case 2: // 等待输入帐号密码
			if(ssid_pass_ok()){
				system("rm /kvmapp/kvm/wifi_try_connect");
				system("/etc/init.d/S30wifi restart");
				kvm_sys_state.wifi_config_process = 3;
				kvm_sys_state.sub_page = 5;
			}
			break;
		case 3: // 尝试连接wifi
			time::sleep_ms(WIFI_CONNECTION_DELAY);
			if(wifi_connected()){
				// 连上了
				kvm_sys_state.wifi_config_process = -1;
				kvm_sys_state.page = 0;
				kvm_sys_state.sub_page = 0;
			} else {
				// 没连上
				kvm_sys_state.wifi_config_process = 0;
				kvm_sys_state.sub_page = 0;
			}
			break;
	}
}

uint8_t kvm_reset_password(void)
{
	FILE *fp = popen("bash", "w");
    if (fp == NULL) {
        perror("popen");
        return 0;
    }

    fputs("passwd root\n", fp);
	time::sleep_ms(10);
    fputs("root\n", fp);
	time::sleep_ms(10);
    fputs("root\n", fp);
	time::sleep_ms(10);
    fputs("rm /etc/kvm/pwd\n", fp);
	time::sleep_ms(10);
    fputs("sync\n", fp);
	time::sleep_ms(10);
    fputs("exit\n", fp); // 退出 bash

    if (pclose(fp) == -1) {
        perror("pclose");
        return 1;
    }
    return 0;
}