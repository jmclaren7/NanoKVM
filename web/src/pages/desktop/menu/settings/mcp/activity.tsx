import { useEffect, useState } from 'react';
import clsx from 'clsx';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/mcp.ts';
import type { MCPActivity } from '@/api/mcp.ts';

export const Activity = () => {
  const { t } = useTranslation();
  const [activities, setActivities] = useState<MCPActivity[]>([]);

  useEffect(() => {
    let active = true;

    function load() {
      api
        .getMCPActivity()
        .then((rsp) => {
          if (active && rsp.code === 0) setActivities(rsp.data.activities);
        })
        .catch(() => {
          // The next one follows soon.
        });
    }

    load();
    const timer = window.setInterval(load, 5000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, []);

  function describe(activity: MCPActivity) {
    if (activity.result === 'refused') return t('settings.mcp.refused');
    const failed = activity.result === 'failed' ? ` (${t('settings.mcp.toolFailed')})` : '';
    return `${activity.key}: ${activity.tool}${failed}`;
  }

  return (
    <div className="flex flex-col space-y-3">
      <div className="flex flex-col space-y-1">
        <span className="text-sm font-medium">{t('settings.mcp.activity')}</span>
        <span className="text-xs text-neutral-500">{t('settings.mcp.activityDesc')}</span>
      </div>

      <div className="flex max-h-64 flex-col divide-y divide-neutral-800 overflow-y-auto rounded-xl border border-neutral-700/50 bg-neutral-800/40">
        {activities.length === 0 && (
          <span className="px-4 py-3.5 text-sm text-neutral-500">
            {t('settings.mcp.noActivity')}
          </span>
        )}
        {activities.map((activity, index) => (
          <div key={activities.length - index} className="flex flex-col space-y-1 px-4 py-2.5">
            <span
              className={clsx(
                'break-words text-sm',
                activity.result === 'ok' ? 'text-neutral-300' : 'text-amber-500'
              )}
            >
              {describe(activity)}
              {activity.count > 1 && ` × ${activity.count}`}
            </span>
            <span className="text-xs text-neutral-500">
              {new Date(activity.time * 1000).toLocaleString()} · {activity.client}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
};
