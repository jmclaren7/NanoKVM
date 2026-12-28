import { useEffect, useState } from 'react';
import { useAuth } from '@/contexts/auth.ts';
import { App, Switch, Tooltip } from 'antd';
import { CircleAlertIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/vm.ts';

// The server's code for refusing SSH while root has the default password.
const ERR_DEFAULT_PASSWORD = -2;

export const Ssh = () => {
  const { t } = useTranslation();
  const { account } = useAuth();
  const isAdmin = account.role === 'admin';
  const { message } = App.useApp();

  const [isEnabled, setIsEnabled] = useState(false);
  const [hasDefaultPassword, setHasDefaultPassword] = useState(false);
  const [isLoading, setIsLoading] = useState(false);

  useEffect(() => {
    setIsLoading(true);

    api
      .getSSHState()
      .then((rsp) => {
        if (rsp.data?.enabled) {
          setIsEnabled(true);
          setHasDefaultPassword(!!rsp.data.defaultPassword);
        }
      })
      .finally(() => {
        setIsLoading(false);
      });
  }, []);

  async function update() {
    if (isLoading) return;
    setIsLoading(true);

    const rsp = isEnabled ? await api.disableSSH() : await api.enableSSH();
    setIsLoading(false);

    if (rsp.code !== 0) {
      console.log(rsp.msg);
      message.error(
        rsp.code === ERR_DEFAULT_PASSWORD
          ? t('settings.device.ssh.defaultPasswordRefused')
          : rsp.msg
      );
      return;
    }

    setIsEnabled(!isEnabled);
    setHasDefaultPassword(false);
  }

  return (
    <div className="flex items-center justify-between">
      <div className="flex flex-col space-y-1">
        <div className="flex items-center space-x-2">
          <span>SSH</span>

          <Tooltip
            title={t('settings.device.ssh.tip')}
            className="cursor-pointer"
            placement="right"
            styles={{ root: { maxWidth: '400px' } }}
          >
            <CircleAlertIcon className="text-neutral-500" size={14} />
          </Tooltip>
        </div>
        <span className="text-xs text-neutral-500">{t('settings.device.ssh.description')}</span>
        {!isAdmin && <span className="text-xs text-neutral-500">{t('settings.adminOnly')}</span>}
        {hasDefaultPassword && (
          <span className="text-xs text-red-500">{t('settings.device.ssh.defaultPassword')}</span>
        )}
      </div>

      <Switch checked={isEnabled} loading={isLoading} disabled={!isAdmin} onChange={update} />
    </div>
  );
};
