import { useEffect, useState } from 'react';
import { useAuth } from '@/contexts/auth.ts';
import { Button, Input, Modal, Popconfirm } from 'antd';
import { useTranslation } from 'react-i18next';

import { getTLS } from '@/api/vm.ts';
import { renewCertificate, uploadCertificate } from '@/lib/https.ts';

type CertificateInfo = {
  madeByDevice: boolean;
  names: string[];
  notAfter: number;
  fingerprint: string;
};

export const Certificate = () => {
  const { t } = useTranslation();
  const { account } = useAuth();
  const isAdmin = account.role === 'admin';

  // Empty while the device uses plain HTTP.
  const [certificate, setCertificate] = useState<CertificateInfo | null>(null);
  const [isModalOpen, setIsModalOpen] = useState(false);
  const [crt, setCrt] = useState('');
  const [key, setKey] = useState('');
  const [message, setMessage] = useState('');
  const [isLoading, setIsLoading] = useState(false);
  const [isRestarting, setIsRestarting] = useState(false);

  useEffect(() => {
    if (!isAdmin) return;
    getTLS()
      .then((rsp) => {
        if (rsp.code === 0) setCertificate(rsp.data.certificate);
      })
      .catch(() => {});
  }, [isAdmin]);

  async function change(request: () => ReturnType<typeof renewCertificate>) {
    if (isLoading) return;
    setIsLoading(true);
    setMessage('');

    const refusal = await request();
    setIsLoading(false);
    if (refusal) {
      setMessage(refusal.code === -2 ? refusal.msg : t('settings.network.tls.failed'));
      return;
    }

    closeModal();
    setIsRestarting(true);
  }

  // Does not keep the key in the page.
  function closeModal() {
    setIsModalOpen(false);
    setCrt('');
    setKey('');
    setMessage('');
  }

  // The role can change while this page is open.
  if (!isAdmin || !certificate) return null;

  return (
    <div className="flex items-start justify-between space-x-5">
      <div className="flex min-w-0 flex-col space-y-1">
        <span>{t('settings.network.tls.certificate')}</span>
        <span className="text-xs text-neutral-500">
          {certificate.madeByDevice
            ? t('settings.network.tls.madeByDevice')
            : t('settings.network.tls.ownCertificate')}
        </span>
        <span className="break-words text-xs text-neutral-500">
          {t('settings.network.tls.names', {
            names: certificate.names.join(', '),
            date: new Date(certificate.notAfter * 1000).toLocaleDateString(),
            interpolation: { escapeValue: false }
          })}
        </span>
        <span className="break-words text-xs text-neutral-500">
          {t('settings.network.tls.fingerprint', { value: certificate.fingerprint })}
        </span>
        {isRestarting && <span className="text-xs">{t('settings.network.tls.restarting')}</span>}
        {!isModalOpen && message && <span className="text-xs text-red-500">{message}</span>}
      </div>

      <div className="flex shrink-0 space-x-2">
        <Button size="small" disabled={isRestarting} onClick={() => setIsModalOpen(true)}>
          {t('settings.network.tls.upload')}
        </Button>
        <Popconfirm
          title={t('settings.network.tls.renewConfirm')}
          styles={{ root: { maxWidth: '360px' } }}
          okText={t('settings.network.tls.okBtn')}
          cancelText={t('settings.network.tls.cancelBtn')}
          onConfirm={() => change(renewCertificate)}
        >
          <Button size="small" disabled={isRestarting} loading={isLoading && !isModalOpen}>
            {t('settings.network.tls.renew')}
          </Button>
        </Popconfirm>
      </div>

      <Modal
        title={t('settings.network.tls.certificate')}
        open={isModalOpen}
        centered={true}
        okText={t('settings.network.tls.okBtn')}
        cancelText={t('settings.network.tls.cancelBtn')}
        okButtonProps={{ disabled: !crt.trim() || !key.trim() }}
        confirmLoading={isLoading}
        onOk={() => change(() => uploadCertificate(crt, key))}
        onCancel={closeModal}
      >
        <div className="flex flex-col space-y-3 py-3">
          <span className="text-xs text-neutral-400">{t('settings.network.tls.uploadDesc')}</span>
          <span>{t('settings.network.tls.certificateFile')}</span>
          <Input.TextArea
            value={crt}
            rows={6}
            spellCheck={false}
            placeholder="-----BEGIN CERTIFICATE-----"
            onChange={(e) => setCrt(e.target.value)}
          />
          <span>{t('settings.network.tls.keyFile')}</span>
          <Input.TextArea
            value={key}
            rows={6}
            spellCheck={false}
            autoComplete="off"
            placeholder="-----BEGIN PRIVATE KEY-----"
            onChange={(e) => setKey(e.target.value)}
          />
          {message && <span className="text-sm text-red-500">{message}</span>}
        </div>
      </Modal>
    </div>
  );
};
