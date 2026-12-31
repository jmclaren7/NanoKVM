export type State = 'notInstall' | 'notRunning' | 'notLogin' | 'stopped' | 'running';

export type Status = {
  state: State;
  name: string;
  ip: string;
  account: string;
  version: string; // empty if unknown
  updateVersion: string; // set if it can be installed: not installed yet, or outdated
  updating: boolean;
  viaTailscale: boolean; // this page is open over Tailscale
};
