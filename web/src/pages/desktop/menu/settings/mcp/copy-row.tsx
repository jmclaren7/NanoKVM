import { useState } from 'react';
import { Button, message } from 'antd';
import { CheckIcon, CopyIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

async function writeClipboardText(text: string) {
  if (window.isSecureContext === true && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return;
    } catch {
      // Fall through to the legacy path for HTTP deployments and browser quirks.
    }
  }

  const textArea = document.createElement('textarea');
  const selection = document.getSelection();
  const selectedRange = selection && selection.rangeCount > 0 ? selection.getRangeAt(0) : null;

  textArea.value = text;
  textArea.setAttribute('readonly', '');
  textArea.style.position = 'fixed';
  textArea.style.left = '-9999px';
  textArea.style.top = '0';
  document.body.appendChild(textArea);
  textArea.focus();
  textArea.select();
  textArea.setSelectionRange(0, text.length);

  try {
    if (!document.execCommand('copy')) {
      throw new Error('copy command failed');
    }
  } finally {
    document.body.removeChild(textArea);
    if (selectedRange && selection) {
      selection.removeAllRanges();
      selection.addRange(selectedRange);
    }
  }
}

type CopyRowProps = {
  label?: string;
  value: string;
};

export const CopyRow = ({ label, value }: CopyRowProps) => {
  const { t } = useTranslation();
  const [isCopied, setIsCopied] = useState(false);

  async function copy() {
    try {
      await writeClipboardText(value);
      setIsCopied(true);
      window.setTimeout(() => setIsCopied(false), 2000);
    } catch {
      message.error(t('settings.mcp.copyFailed'));
    }
  }

  return (
    <div className="flex flex-col space-y-2 rounded-xl border border-neutral-700/50 bg-neutral-800/40 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between sm:space-y-0">
      {label && <span className="w-24 shrink-0 text-sm font-medium text-neutral-400">{label}</span>}
      <div className="flex min-w-0 flex-1 items-center justify-between gap-2">
        <span className="min-w-0 flex-1 select-all break-all font-mono text-sm text-neutral-300">
          {value}
        </span>
        <Button
          type="text"
          size="small"
          className="shrink-0 text-neutral-400 hover:text-white"
          icon={
            isCopied ? <CheckIcon size={15} className="text-green-500" /> : <CopyIcon size={15} />
          }
          onClick={copy}
        />
      </div>
    </div>
  );
};
