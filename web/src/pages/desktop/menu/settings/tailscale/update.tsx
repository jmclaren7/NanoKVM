import { useEffect, useRef, useState } from 'react';
import { Alert, Button, Modal } from 'antd';
import { LoaderCircleIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/extensions/tailscale.ts';

import type { Status } from './types.ts';

const POLL_INTERVAL = 3 * 1000;
// Longer than the device needs to try a new version and to go back to the old one.
const MAX_SILENCE = 6 * 60 * 1000;

type UpdateProps = {
  status: Status;
  isUpdating: boolean;
  setIsUpdating: (isUpdating: boolean) => void;
  onFinish: (status: Status) => void;
};

export const Update = ({ status, isUpdating, setIsUpdating, onFinish }: UpdateProps) => {
  const { t } = useTranslation();

  const [isModalOpen, setIsModalOpen] = useState(false);
  const [errMsg, setErrMsg] = useState('');
  const isMounted = useRef(true);

  useEffect(() => {
    isMounted.current = true;
    // Somebody else has started it, or this page was reloaded.
    if (status.updating) {
      run(() => Promise.resolve());
    }
    return () => {
      isMounted.current = false;
    };
  }, []);

  async function run(start: () => Promise<unknown>) {
    setIsModalOpen(false);
    setErrMsg('');
    setIsUpdating(true);

    try {
      await start();
    } catch {
      // This request can break off with the connection. The status tells the result.
    }
    const result = await waitForEnd();

    if (!isMounted.current) return;
    setIsUpdating(false);
    if (!result) {
      setErrMsg(t('settings.tailscale.update.noAnswer'));
      return;
    }
    onFinish(result);
    if (result.updateVersion) {
      setErrMsg(t('settings.tailscale.update.failed', { version: result.version }));
    }
  }

  async function waitForEnd(): Promise<Status | undefined> {
    let lastAnswer = Date.now();
    while (isMounted.current && Date.now() - lastAnswer < MAX_SILENCE) {
      try {
        const rsp = await api.getStatus();
        if (rsp.code === 0) {
          if (!rsp.data.updating) return rsp.data;
          lastAnswer = Date.now();
        }
      } catch {
        // no connection
      }
      await new Promise((resolve) => setTimeout(resolve, POLL_INTERVAL));
    }
    return undefined;
  }

  const versions = { version: status.version, newVersion: status.updateVersion };

  return (
    <div className="flex flex-col space-y-3 pb-3 pt-2">
      <div className="flex justify-between">
        <span>{t('settings.tailscale.update.version')}</span>
        <span>{status.version || '-'}</span>
      </div>

      {isUpdating && (
        <div className="flex flex-col items-center space-y-3 pt-5 text-neutral-400">
          <LoaderCircleIcon className="animate-spin" size={18} />
          <span>{t('settings.tailscale.update.updating')}</span>
          {status.viaTailscale && <span>{t('settings.tailscale.update.updatingRemote')}</span>}
        </div>
      )}

      {!isUpdating && status.updateVersion && (
        <div className="flex items-center justify-between">
          <span className="text-green-500">
            {t('settings.tailscale.update.available', versions)}
          </span>
          <Button type="primary" size="small" onClick={() => setIsModalOpen(true)}>
            {t('settings.tailscale.update.update')}
          </Button>
        </div>
      )}

      {errMsg && <span className="text-red-500">{errMsg}</span>}

      <Modal
        title={t('settings.tailscale.update.title', versions)}
        open={isModalOpen}
        centered={true}
        okText={t('settings.tailscale.update.update')}
        cancelText={t('settings.tailscale.update.cancel')}
        onOk={() => run(api.update)}
        onCancel={() => setIsModalOpen(false)}
      >
        <div className="flex flex-col space-y-5 py-5">
          <span>{t('settings.tailscale.update.desc', versions)}</span>
          {status.viaTailscale && (
            <Alert type="warning" showIcon message={t('settings.tailscale.update.remote')} />
          )}
        </div>
      </Modal>
    </div>
  );
};
