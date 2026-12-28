import { useState } from 'react';
import { Switch } from 'antd';
import { useTranslation } from 'react-i18next';

import * as ls from '@/lib/localstorage.ts';

export const AutoCheck = () => {
  const { t } = useTranslation();
  const [enabled, setEnabled] = useState(ls.getAutoCheckUpdate);

  function change(nextEnabled: boolean) {
    ls.setAutoCheckUpdate(nextEnabled);
    setEnabled(nextEnabled);
  }

  return (
    <div className="mt-6 flex items-start justify-between gap-4">
      <div className="min-w-0 flex-1 space-y-1">
        <div>{t('settings.update.autoCheck.title')}</div>
        <div className="text-xs text-neutral-500">{t('settings.update.autoCheck.desc')}</div>
      </div>
      <Switch className="shrink-0" checked={enabled} onChange={change} />
    </div>
  );
};
