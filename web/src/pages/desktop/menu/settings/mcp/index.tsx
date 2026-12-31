import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Alert, Divider, message, Modal, Switch } from 'antd';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/mcp.ts';
import type { MCPConfig } from '@/api/mcp.ts';
import { isPlainHttp } from '@/lib/https.ts';
import { getBaseUrl } from '@/lib/service.ts';

import { Activity } from './activity.tsx';
import { CopyRow } from './copy-row.tsx';
import { Keys } from './keys.tsx';

function responseMessage(rsp: { msg?: string; message?: string }) {
  return rsp.msg || rsp.message || '';
}

export const MCP = () => {
  const { t } = useTranslation();
  const [modal, contextHolder] = Modal.useModal();
  const [config, setConfig] = useState<MCPConfig>({
    enabled: false,
    keys: [],
    transitioning: false
  });
  const [isLoading, setIsLoading] = useState(false);
  const isLoadingRef = useRef(false);
  const silentRefreshRef = useRef(false);
  const actionVersionRef = useRef(0);

  const endpoint = useMemo(() => `${getBaseUrl('http')}/api/mcp`, []);

  const updateLoading = useCallback((loading: boolean) => {
    isLoadingRef.current = loading;
    setIsLoading(loading);
  }, []);

  const getConfig = useCallback(
    (silent = false) => {
      if (silent) {
        if (isLoadingRef.current || silentRefreshRef.current) return;
        silentRefreshRef.current = true;
      } else {
        updateLoading(true);
      }
      const actionVersion = actionVersionRef.current;

      api
        .getMCPConfig()
        .then((rsp) => {
          if (rsp.code !== 0) {
            if (!silent) message.error(t('settings.mcp.failed'));
            return;
          }
          if (silent && actionVersion !== actionVersionRef.current) return;
          setConfig(rsp.data);
        })
        .catch(() => {
          if (!silent) message.error(t('settings.mcp.failed'));
        })
        .finally(() => {
          if (silent) silentRefreshRef.current = false;
          else updateLoading(false);
        });
    },
    [t, updateLoading]
  );

  useEffect(() => {
    getConfig();
    const timer = window.setInterval(() => getConfig(true), 3000);
    return () => window.clearInterval(timer);
  }, [getConfig]);

  function updateEnabled(enabled: boolean) {
    if (isLoading) return;
    actionVersionRef.current += 1;
    updateLoading(true);
    api
      .setMCPEnabled(enabled)
      .then((rsp) => {
        if (rsp.code !== 0) {
          message.error(responseMessage(rsp) || t('settings.mcp.failed'));
          return;
        }
        setConfig(rsp.data);
      })
      .catch(() => message.error(t('settings.mcp.failed')))
      .finally(() => updateLoading(false));
  }

  function setEnabled(enabled: boolean) {
    if (!enabled) {
      updateEnabled(false);
      return;
    }

    modal.confirm({
      title: t('settings.mcp.enableConfirmTitle'),
      content: (
        <div className="flex flex-col space-y-3 text-sm text-neutral-400">
          <span>{t('settings.mcp.securityWarning')}</span>
          {isPlainHttp() && <span className="text-red-400">{t('settings.mcp.httpWarning')}</span>}
        </div>
      ),
      okText: t('settings.mcp.okBtn'),
      cancelText: t('settings.mcp.cancelBtn'),
      onOk: () => updateEnabled(true)
    });
  }

  // Something changed here, so an answer that is still on its way is outdated.
  const refresh = useCallback(() => {
    actionVersionRef.current += 1;
    getConfig();
  }, [getConfig]);

  return (
    <>
      {contextHolder}
      <div className="text-base">{t('settings.mcp.title')}</div>
      <Divider className="opacity-50" />

      <div className="flex flex-col space-y-6">
        <Alert type="warning" showIcon message={t('settings.mcp.securityWarning')} />
        {isPlainHttp() && <Alert type="error" showIcon message={t('settings.mcp.httpWarning')} />}

        <div className="flex items-center justify-between">
          <div className="flex flex-col space-y-1 pr-4">
            <span className="text-sm font-medium">{t('settings.mcp.service')}</span>
            <span className="text-xs text-neutral-500">{t('settings.mcp.serviceDesc')}</span>
          </div>
          <Switch
            checked={config.enabled}
            loading={isLoading || config.transitioning}
            disabled={config.transitioning}
            onChange={(enabled) => setEnabled(enabled)}
          />
        </div>

        {config.enabled && <CopyRow label={t('settings.mcp.endpoint')} value={endpoint} />}

        <Keys keys={config.keys} onChange={refresh} />
        <Activity />
      </div>
    </>
  );
};
