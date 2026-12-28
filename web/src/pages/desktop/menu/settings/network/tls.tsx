import { useEffect, useState } from 'react';
import { useAuth } from '@/contexts/auth.ts';
import { Switch, Tooltip } from 'antd';
import { CircleAlertIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/vm.ts';
import { switchHttps } from '@/lib/https.ts';

export const Tls = () => {
  const { t } = useTranslation();
  const { account } = useAuth();
  const isAdmin = account.role === 'admin';

  const [isEnabled, setIsEnabled] = useState(false);
  const [isLoading, setIsLoading] = useState(false);
  const [isFailed, setIsFailed] = useState(false);

  useEffect(() => {
    setIsEnabled(window.location.protocol === 'https:');
    if (!isAdmin) return;

    // Behind a proxy, the page can be on HTTPS while the device is not.
    api
      .getTLS()
      .then((rsp) => {
        if (rsp.code === 0) setIsEnabled(rsp.data.enabled);
      })
      .catch(() => {});
  }, [isAdmin]);

  async function update() {
    if (isLoading) return;
    setIsLoading(true);
    setIsFailed(false);

    const enable = !isEnabled;
    const refusal = await switchHttps(enable);
    if (refusal) {
      setIsLoading(false);
      setIsFailed(true);
      return;
    }
    setIsEnabled(enable);
  }

  return (
    <div className="flex items-center justify-between">
      <div className="flex flex-col space-y-1">
        <div className="flex items-center space-x-2">
          <span>HTTPS</span>

          <Tooltip
            title={t('settings.network.tls.tip')}
            className="cursor-pointer"
            placement="right"
            styles={{ root: { maxWidth: '400px' } }}
          >
            <CircleAlertIcon className="text-neutral-500" size={14} />
          </Tooltip>
        </div>
        <span className="text-xs text-neutral-500">{t('settings.network.tls.description')}</span>
        {!isAdmin && <span className="text-xs text-neutral-500">{t('settings.adminOnly')}</span>}
        {isLoading && <span className="text-xs">{t('settings.network.tls.restarting')}</span>}
        {isFailed && (
          <span className="text-xs text-red-500">{t('settings.network.tls.failed')}</span>
        )}
      </div>

      <Switch checked={isEnabled} loading={isLoading} disabled={!isAdmin} onChange={update} />
    </div>
  );
};
