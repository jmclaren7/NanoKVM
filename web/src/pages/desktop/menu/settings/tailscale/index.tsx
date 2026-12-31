import { useEffect, useState } from 'react';
import { useAuth } from '@/contexts/auth.ts';
import { Divider } from 'antd';
import { LoaderCircleIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/extensions/tailscale.ts';

import { Device } from './device.tsx';
import { Header } from './header.tsx';
import { Install } from './install.tsx';
import { Login } from './login.tsx';
import { Overview } from './overview.tsx';
import { Run } from './run.tsx';
import type { Status } from './types.ts';
import { Update } from './update.tsx';

type TailscaleProps = {
  setIsLocked: (isLocked: boolean) => void;
};

export const Tailscale = ({ setIsLocked }: TailscaleProps) => {
  const { t } = useTranslation();
  const { account } = useAuth();
  const isAdmin = account.role === 'admin';

  const [isLoading, setIsLoading] = useState(false);
  const [status, setStatus] = useState<Status>();
  const [isUpdating, setIsUpdating] = useState(false);
  const [errMsg, setErrMsg] = useState('');

  useEffect(() => {
    getStatus();
  }, []);

  function getStatus() {
    if (isLoading) return;
    setIsLoading(true);

    api
      .getStatus()
      .then((rsp) => {
        if (rsp.code !== 0) {
          setErrMsg(rsp.msg);
          return;
        }

        setStatus(rsp.data);
      })
      .catch((err) => {
        setErrMsg(err?.message || 'Failed to get status');
      })
      .finally(() => {
        setIsLoading(false);
      });
  }

  function updateIsUpdating(isUpdating: boolean) {
    setIsUpdating(isUpdating);
    setIsLocked(isUpdating);
  }

  return (
    <>
      <Header state={isUpdating ? undefined : status?.state} onSuccess={getStatus} />
      <Divider className="opacity-50" />

      {isLoading ? (
        <div className="flex w-full items-center justify-center space-x-2 pt-5 text-neutral-500">
          <LoaderCircleIcon className="animate-spin" size={18} />
          <span>{t('settings.tailscale.loading')}</span>
        </div>
      ) : !isAdmin ? (
        <>
          {status && <Overview status={status} />}

          {errMsg && <div className="pt-5 text-red-500">{errMsg}</div>}
        </>
      ) : (
        <>
          {status?.state === 'notInstall' && (
            <Install
              version={status.updateVersion}
              setIsLocked={setIsLocked}
              onSuccess={getStatus}
            />
          )}

          {status && status.state !== 'notInstall' && (
            <Update
              status={status}
              isUpdating={isUpdating}
              setIsUpdating={updateIsUpdating}
              onFinish={setStatus}
            />
          )}

          {!isUpdating && (
            <>
              {status?.state === 'notRunning' && <Run onSuccess={getStatus} />}

              {status?.state === 'notLogin' && <Login onSuccess={getStatus} />}

              {(status?.state === 'stopped' || status?.state === 'running') && (
                <Device status={status} onLogout={getStatus} />
              )}
            </>
          )}

          {errMsg && <div className="pt-5 text-red-500">{errMsg}</div>}
        </>
      )}
    </>
  );
};
