import { useState } from 'react';
import { Alert, Button, Form, Input, message, Modal, Select, Tag } from 'antd';
import { PlusIcon, Trash2Icon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/mcp.ts';
import type { MCPKey } from '@/api/mcp.ts';

import { CopyRow } from './copy-row.tsx';

type KeysProps = {
  keys: MCPKey[];
  onChange: () => void;
};

type NewKeyValues = {
  name: string;
  expiresInDays: number;
};

const formatDate = (seconds: number) => new Date(seconds * 1000).toLocaleDateString();

export const Keys = ({ keys, onChange }: KeysProps) => {
  const { t } = useTranslation();
  const [modal, contextHolder] = Modal.useModal();
  const [form] = Form.useForm<NewKeyValues>();
  const [isOpen, setIsOpen] = useState(false);
  const [isCreating, setIsCreating] = useState(false);
  const [newKey, setNewKey] = useState('');

  function open() {
    setNewKey('');
    setIsOpen(true);
  }

  async function create(values: NewKeyValues) {
    setIsCreating(true);
    try {
      const rsp = await api.createMCPKey(values.name, values.expiresInDays);
      if (rsp.code !== 0) {
        message.error(rsp.msg || t('settings.mcp.failed'));
        return;
      }
      setNewKey(rsp.data.key);
      onChange();
    } catch {
      message.error(t('settings.mcp.failed'));
    } finally {
      setIsCreating(false);
    }
  }

  function revoke(key: MCPKey) {
    modal.confirm({
      title: t('settings.mcp.revokeConfirmTitle', { name: key.name }),
      content: (
        <span className="text-sm text-neutral-400">{t('settings.mcp.revokeConfirmDesc')}</span>
      ),
      okText: t('settings.mcp.revoke'),
      okButtonProps: { danger: true },
      cancelText: t('settings.mcp.cancelBtn'),
      onOk: async () => {
        try {
          const rsp = await api.revokeMCPKey(key.id);
          if (rsp.code !== 0) message.error(rsp.msg || t('settings.mcp.failed'));
        } catch {
          message.error(t('settings.mcp.failed'));
        }
        onChange();
      }
    });
  }

  function describe(key: MCPKey) {
    const created =
      key.owner &&
      t('settings.mcp.createdBy', { name: key.owner, date: formatDate(key.createdAt) });
    const expiry = key.expiresAt
      ? t('settings.mcp.expires', { date: formatDate(key.expiresAt) })
      : t('settings.mcp.noExpiry');
    return [created, expiry].filter(Boolean).join(' · ');
  }

  const lifetimes = [
    ...[7, 30, 90].map((count) => ({ value: count, label: t('settings.mcp.days', { count }) })),
    { value: 365, label: t('settings.mcp.oneYear') },
    { value: 0, label: t('settings.mcp.noExpiry') }
  ];

  return (
    <div className="flex flex-col space-y-3">
      {contextHolder}
      <div className="flex items-center justify-between">
        <div className="flex flex-col space-y-1 pr-4">
          <span className="text-sm font-medium">{t('settings.mcp.keys')}</span>
          <span className="text-xs text-neutral-500">{t('settings.mcp.keysDesc')}</span>
        </div>
        <Button size="small" icon={<PlusIcon size={14} />} onClick={open}>
          {t('settings.mcp.newKey')}
        </Button>
      </div>

      <div className="flex flex-col divide-y divide-neutral-800 rounded-xl border border-neutral-700/50 bg-neutral-800/40">
        {keys.length === 0 && (
          <span className="px-4 py-3.5 text-sm text-neutral-500">{t('settings.mcp.noKeys')}</span>
        )}
        {keys.map((key) => (
          <div key={key.id} className="flex items-center justify-between gap-2 px-4 py-3">
            <div className="flex min-w-0 flex-col space-y-1">
              <div className="flex min-w-0 items-center gap-2 text-sm">
                <span className="truncate">{key.name}</span>
                {key.expired && <Tag color="red">{t('settings.mcp.expired')}</Tag>}
              </div>
              <span className="text-xs text-neutral-500">{describe(key)}</span>
            </div>
            {key.canRevoke && (
              <Button
                type="text"
                size="small"
                danger
                title={t('settings.mcp.revoke')}
                aria-label={`${t('settings.mcp.revoke')}: ${key.name}`}
                icon={<Trash2Icon size={15} />}
                onClick={() => revoke(key)}
              />
            )}
          </div>
        ))}
      </div>

      <Modal
        title={newKey ? t('settings.mcp.keyCreatedTitle') : t('settings.mcp.newKey')}
        open={isOpen}
        destroyOnHidden
        maskClosable={!newKey}
        onCancel={() => setIsOpen(false)}
        footer={
          newKey ? (
            <Button type="primary" onClick={() => setIsOpen(false)}>
              {t('settings.mcp.done')}
            </Button>
          ) : (
            <>
              <Button onClick={() => setIsOpen(false)}>{t('settings.mcp.cancelBtn')}</Button>
              <Button type="primary" loading={isCreating} onClick={() => form.submit()}>
                {t('settings.mcp.createKey')}
              </Button>
            </>
          )
        }
      >
        {newKey ? (
          <div className="flex flex-col space-y-4 py-2">
            <Alert type="warning" showIcon message={t('settings.mcp.keyCreatedDesc')} />
            <CopyRow value={newKey} />
          </div>
        ) : (
          <Form
            form={form}
            layout="vertical"
            preserve={false}
            initialValues={{ expiresInDays: 90 }}
            onFinish={create}
          >
            <Form.Item
              name="name"
              label={t('settings.mcp.keyName')}
              rules={[{ required: true, whitespace: true, message: '' }]}
            >
              <Input
                maxLength={40}
                placeholder={t('settings.mcp.keyNamePlaceholder')}
                autoFocus
                onPressEnter={() => form.submit()}
              />
            </Form.Item>
            <Form.Item name="expiresInDays" label={t('settings.mcp.keyExpiry')}>
              <Select options={lifetimes} />
            </Form.Item>
          </Form>
        )}
      </Modal>
    </div>
  );
};
