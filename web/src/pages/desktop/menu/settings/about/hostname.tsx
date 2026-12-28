import { useEffect, useState } from 'react';
import { CheckOutlined, CloseOutlined } from '@ant-design/icons';
import { Button, Input } from 'antd';
import { ClipboardPenIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/vm.ts';

// The server accepts the same names: one RFC 1123 label.
const HOSTNAME_PATTERN = /^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$/;

export const Hostname = ({ editable = false }: { editable?: boolean }) => {
  const { t } = useTranslation();

  const [isLoading, setIsLoading] = useState(false);
  const [hostname, setHostname] = useState('');

  const [editState, setEditState] = useState<'' | 'editing' | 'edited'>('');
  const [input, setInput] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    getHostname();
  }, []);

  function getHostname() {
    setIsLoading(true);

    api
      .getHostname()
      .then((rsp) => {
        if (rsp.data?.hostname) {
          setHostname(rsp.data?.hostname);
        }
      })
      .finally(() => {
        setIsLoading(false);
      });
  }

  function showInput() {
    setInput(hostname);
    setError('');
    setEditState('editing');
  }

  function update() {
    const name = input.trim();
    if (name === hostname) {
      setEditState('');
      return;
    }

    if (!HOSTNAME_PATTERN.test(name)) {
      setError(t('settings.about.hostnameInvalid'));
      return;
    }

    if (isLoading) return;
    setIsLoading(true);
    setError('');

    api
      .setHostname(name)
      .then((rsp) => {
        if (rsp.code !== 0) {
          console.log(rsp.msg);
          setError(t('settings.about.hostnameFailed'));
          return;
        }

        setHostname(name);
        setEditState('edited');
      })
      .catch(() => setError(t('settings.about.hostnameFailed')))
      .finally(() => {
        setIsLoading(false);
      });
  }

  return (
    <div className="space-y-1">
      <div className="flex w-full items-center justify-between">
        <span>{t('settings.about.hostname')}</span>

        {editState === 'editing' ? (
          <div className="flex items-center space-x-1">
            <Input
              disabled={isLoading}
              style={{ width: 150 }}
              value={input}
              status={error ? 'error' : undefined}
              onChange={(e) => {
                setInput(e.target.value);
                setError('');
              }}
            />
            <Button size="small" icon={<CheckOutlined />} onClick={update} />
            <Button size="small" icon={<CloseOutlined />} onClick={() => setEditState('')} />
          </div>
        ) : (
          <div className="flex items-center space-x-2">
            <span>{hostname}</span>
            {editable && (
              <div
                className="size-[16px] cursor-pointer text-neutral-500 hover:text-blue-500"
                onClick={showInput}
              >
                <ClipboardPenIcon size={16} />
              </div>
            )}
          </div>
        )}
      </div>

      {editState === 'editing' && error && (
        <div className="flex w-full justify-end text-xs text-red-500">{error}</div>
      )}

      {editState === 'edited' && (
        <div className="flex w-full justify-end text-xs text-green-500">
          {t('settings.about.hostnameUpdated')}
        </div>
      )}
    </div>
  );
};
