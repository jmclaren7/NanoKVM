import { Card, Switch } from 'antd';
import { useTranslation } from 'react-i18next';

import type { Status } from './types.ts';

type OverviewProps = {
  status: Status;
};

// Overview is the page of an account that may see the Tailscale status but not
// change it: every control behind the other views is limited to administrators.
export const Overview = ({ status }: OverviewProps) => {
  const { t } = useTranslation();

  const isBound = status.state === 'running' || status.state === 'stopped';

  return (
    <div className="flex flex-col space-y-6 pt-5">
      {status.state === 'notInstall' && <Card>{t('settings.tailscale.notInstall')}</Card>}
      {status.state === 'notRunning' && <Card>{t('settings.tailscale.notRunning')}</Card>}
      {status.state === 'notLogin' && <Card>{t('settings.tailscale.notLogin')}</Card>}

      {isBound && (
        <>
          <div className="flex justify-between">
            <span>{t('settings.tailscale.enable')}</span>
            <Switch checked={status.state === 'running'} disabled />
          </div>

          <div className="flex justify-between">
            <span>{t('settings.tailscale.deviceName')}</span>
            <span>{status.name}</span>
          </div>

          <div className="flex justify-between">
            <span>{t('settings.tailscale.deviceIP')}</span>
            <span>{status.ip}</span>
          </div>

          <div className="flex justify-between">
            <span>{t('settings.tailscale.account')}</span>
            <span>{status.account}</span>
          </div>
        </>
      )}

      {status.version && (
        <div className="flex justify-between">
          <span>{t('settings.tailscale.update.version')}</span>
          <span>{status.version}</span>
        </div>
      )}

      <span className="text-xs text-neutral-500">{t('settings.adminOnly')}</span>
    </div>
  );
};
