import { Divider } from 'antd';
import { useTranslation } from 'react-i18next';

import { Information } from './information.tsx';
import { Projects } from './projects.tsx';

export const About = () => {
  const { t } = useTranslation();

  return (
    <>
      <div className="text-base">{t('settings.about.title')}</div>
      <Divider className="opacity-50" />

      <Information />
      <Divider className="opacity-50" />

      <Projects />
    </>
  );
};
