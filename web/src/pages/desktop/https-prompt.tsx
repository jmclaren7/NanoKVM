import { useEffect } from 'react';
import { useAuth } from '@/contexts/auth.ts';
import { Button, notification } from 'antd';
import { useTranslation } from 'react-i18next';

import { getTLS } from '@/api/vm.ts';
import { switchHttps } from '@/lib/https.ts';
import { dismissHttpsPrompt, isHttpsPromptDismissed } from '@/lib/localstorage.ts';

const NOTIFICATION_KEY = 'https_prompt';

// The connection is not encrypted by the device or by a proxy. A page on this
// computer comes through a tunnel, such as SSH.
function isPlainHttp() {
  const { protocol, hostname } = window.location;
  return protocol === 'http:' && !['localhost', '127.0.0.1', '[::1]'].includes(hostname);
}

// An update keeps the protocol of the device, so an administrator is asked once
// per browser whether to change to HTTPS.
export const HttpsPrompt = () => {
  const { t } = useTranslation();
  const { account } = useAuth();
  const isAdmin = account.role === 'admin';
  const [api, contextHolder] = notification.useNotification();

  useEffect(() => {
    if (!isAdmin || !isPlainHttp() || isHttpsPromptDismissed()) return;

    let active = true;

    function close() {
      dismissHttpsPrompt();
      api.destroy(NOTIFICATION_KEY);
    }

    async function enable() {
      close();
      const refusal = await switchHttps(true);
      if (refusal) {
        api.error({ message: t('settings.network.tls.failed') });
      } else {
        api.info({ message: t('settings.network.tls.restarting'), duration: null });
      }
    }

    getTLS()
      .then((rsp) => {
        if (!active || rsp.code !== 0 || rsp.data.enabled) return;

        api.info({
          key: NOTIFICATION_KEY,
          message: t('https.title'),
          description: t('https.description'),
          placement: 'topRight',
          duration: null,
          onClose: dismissHttpsPrompt,
          btn: (
            <div className="flex space-x-2">
              <Button size="small" onClick={close}>
                {t('https.later')}
              </Button>
              <Button size="small" type="primary" onClick={enable}>
                {t('https.enable')}
              </Button>
            </div>
          )
        });
      })
      .catch(() => {});

    return () => {
      active = false;
    };
  }, [api, isAdmin, t]);

  return <>{contextHolder}</>;
};
