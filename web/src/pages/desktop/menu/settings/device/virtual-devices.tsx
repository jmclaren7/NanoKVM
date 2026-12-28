import { useEffect, useState } from 'react';
import { useAuth } from '@/contexts/auth.ts';
import { App, Button, Modal, Switch } from 'antd';
import { useTranslation } from 'react-i18next';

import { cancelDownloadImage, statusImage } from '@/api/download.ts';
import { getHidMode } from '@/api/hid.ts';
import { getMediaState } from '@/api/media.ts';
import * as api from '@/api/virtual-device.ts';

const imageUpdatedEvent = 'nanokvm:image-updated';

export const VirtualDevices = () => {
  const { t } = useTranslation();
  const { message, modal } = App.useApp();
  const { account, hasPermission } = useAuth();
  // Both switches are device settings. The medium state behind the disk hint,
  // and the transfer a disk change can interrupt, belong to the media library.
  const canReadMedia = hasPermission('library.read');
  const canManageMedia = hasPermission('library.write');

  const [isHidOnlyMode, setIsHidOnlyMode] = useState(false);
  const [isDiskEnabled, setIsDiskEnabled] = useState(false);
  const [isNetworkEnabled, setIsNetworkEnabled] = useState(false);
  const [isUSBAccessAllowed, setIsUSBAccessAllowed] = useState(false);
  const [isImageMounted, setIsImageMounted] = useState(false);
  const [isConfirmOpen, setIsConfirmOpen] = useState(false);
  const [loading, setLoading] = useState<'' | 'disk' | 'network' | 'access'>('');

  useEffect(() => {
    getHidOnlyMode();
    getVirtualDevice();
    // The medium state only decides the disk hint, and reading it needs a media
    // grant, so an account without one must not ask for it.
    if (canReadMedia) {
      getImageState();
    }
  }, [canReadMedia]);

  async function getHidOnlyMode() {
    try {
      const rsp = await getHidMode();
      if (rsp.code !== 0) {
        console.log(rsp.msg);
        return;
      }
      setIsHidOnlyMode(rsp.data.mode === 'hid-only');
    } catch (err) {
      console.log(err);
    }
  }

  async function getVirtualDevice() {
    try {
      const rsp = await api.getVirtualDevice();
      if (rsp.code !== 0) {
        console.log(rsp.msg);
        return;
      }

      setIsDiskEnabled(rsp.data.disk);
      setIsNetworkEnabled(rsp.data.network);
      setIsUSBAccessAllowed(rsp.data.networkAccess);
    } catch (err) {
      console.log(err);
    }
  }

  async function getImageState() {
    try {
      const rsp = await getMediaState();
      if (rsp.code !== 0) {
        console.log(rsp.msg);
        return;
      }

      setIsImageMounted(rsp.data?.state === 'image');
    } catch (err) {
      console.log(err);
    }
  }

  async function update(device: 'disk' | 'network') {
    if (loading) return;
    setLoading(device);

    try {
      const rsp = await api.updateVirtualDevice(device);
      if (rsp.code !== 0) {
        // Changing the disk is refused while a transfer or a mounted image holds
        // /data. An account without library.write cannot cancel the transfer and
        // has to see why the switch did not move.
        message.error(rsp.msg || t('settings.device.updateFailed'));
        return;
      }

      await getVirtualDevice();
      if (canReadMedia) {
        await getImageState();
      }

      // the desktop shows the mounted image and the CD-ROM flag too
      window.dispatchEvent(new Event(imageUpdatedEvent));
    } catch (err) {
      console.log(err);
      message.error(t('settings.device.updateFailed'));
    } finally {
      setLoading('');
    }
  }

  async function updateUSBAccess(allow: boolean) {
    if (loading) return;
    setLoading('access');

    try {
      const rsp = await api.setUSBAccess(allow);
      if (rsp.code !== 0) {
        message.error(rsp.msg || t('settings.device.updateFailed'));
        return;
      }

      setIsUSBAccessAllowed(allow);
    } catch (err) {
      console.log(err);
      message.error(t('settings.device.updateFailed'));
    } finally {
      setLoading('');
    }
  }

  function toggleUSBAccess(allow: boolean) {
    if (!allow) {
      updateUSBAccess(false);
      return;
    }

    modal.confirm({
      title: t('settings.device.attention'),
      content: t('settings.device.usbAccessConfirm'),
      okText: t('settings.device.okBtn'),
      cancelText: t('settings.device.cancelBtn'),
      onOk: () => updateUSBAccess(true)
    });
  }

  // enabling the disk takes /data away from the mounted image and from the
  // image downloader, which writes there
  async function toggleDisk() {
    if (isDiskEnabled) {
      await update('disk');
      return;
    }

    setIsConfirmOpen(true);
  }

  // A transfer writes to /data, which the host takes over. Cancelling one needs
  // library.write, so an account without that grant cannot stop it and leaves the
  // toggle to the server, which refuses the change while a transfer holds /data.
  async function stopTransfer() {
    if (!canManageMedia) return;

    try {
      const rsp = await statusImage();
      if (rsp.code !== 0 || rsp.data?.status !== 'in_progress') return;

      const cancel = await cancelDownloadImage();
      if (cancel.code !== 0) {
        console.log(cancel.msg);
      }
    } catch (err) {
      console.log(err);
    }
  }

  if (isHidOnlyMode) {
    return (
      <div className="flex items-center justify-between space-x-10">
        <div className="flex flex-col space-y-1">
          <span>{t('settings.device.hidOnly')}</span>
          <span className="text-xs text-neutral-500">{t('settings.device.hidOnlyDesc')}</span>
        </div>

        <Switch checked={true} disabled={true} />
      </div>
    );
  }

  return (
    <>
      {/* Virtual Disk */}
      <div className="flex items-center justify-between">
        <div className="flex flex-col space-y-1">
          <span>{t('settings.device.disk')}</span>
          <span className="text-xs text-neutral-500">
            {isImageMounted ? t('settings.device.diskLocked') : t('settings.device.diskDesc')}
          </span>
        </div>

        <Switch checked={isDiskEnabled} loading={loading === 'disk'} onChange={toggleDisk} />
      </div>

      <Modal
        title={t('settings.device.attention')}
        open={isConfirmOpen}
        width={520}
        footer={null}
        onCancel={() => setIsConfirmOpen(false)}
      >
        <div className="flex flex-col items-center space-y-1 pb-10">
          <p>
            {/* Without the media grant the mount state cannot be read, so the
                warning has to cover a mounted image as well as a transfer. */}
            {t(
              canReadMedia && !isImageMounted
                ? 'settings.device.diskBreakDownload'
                : 'settings.device.diskCancelMount'
            )}
          </p>
        </div>

        <div className="flex justify-center space-x-3 pb-3">
          <Button
            type="primary"
            loading={loading === 'disk'}
            onClick={async () => {
              setIsConfirmOpen(false);
              await stopTransfer();
              await update('disk');
            }}
          >
            {t('settings.device.okBtn')}
          </Button>
          <Button onClick={() => setIsConfirmOpen(false)}>{t('settings.device.cancelBtn')}</Button>
        </div>
      </Modal>

      {/* Virtual Network */}
      <div className="flex items-center justify-between">
        <div className="flex flex-col space-y-1">
          <span>{t('settings.device.network')}</span>
          <span className="text-xs text-neutral-500">{t('settings.device.networkDesc')}</span>
        </div>

        <Switch
          checked={isNetworkEnabled}
          loading={loading === 'network'}
          onChange={() => update('network')}
        />
      </div>

      {/* Access over Virtual Network: only an administrator decides who can reach the device */}
      <div className="flex items-center justify-between space-x-10">
        <div className="flex flex-col space-y-1">
          <span>{t('settings.device.usbAccess')}</span>
          <span className="text-xs text-neutral-500">{t('settings.device.usbAccessDesc')}</span>
        </div>

        <Switch
          checked={isUSBAccessAllowed}
          loading={loading === 'access'}
          disabled={account.role !== 'admin'}
          onChange={toggleUSBAccess}
        />
      </div>
    </>
  );
};
