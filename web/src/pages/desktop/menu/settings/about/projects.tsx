import { GithubOutlined } from '@ant-design/icons';
import { Tag } from 'antd';
import { useTranslation } from 'react-i18next';

export const Projects = () => {
  const { t } = useTranslation();

  const projects = [
    {
      name: 'jmclaren7/NanoKVM',
      label: t('settings.about.thisProject'),
      color: 'blue',
      description: t('settings.about.thisProjectDesc')
    },
    {
      name: 'sipeed/NanoKVM',
      label: t('settings.about.upstream'),
      color: undefined,
      description: t('settings.about.upstreamDesc')
    }
  ];

  return (
    <>
      <div className="text-neutral-400">{t('settings.about.projects')}</div>

      <div className="mt-5 flex flex-col space-y-3">
        {projects.map((project) => (
          <a
            key={project.name}
            className="flex items-center space-x-4 rounded-lg px-4 py-3 text-neutral-300 outline outline-1 outline-neutral-800 hover:bg-neutral-800 hover:text-white focus:bg-neutral-800"
            href={`https://github.com/${project.name}`}
            target="_blank"
            rel="noreferrer"
          >
            <GithubOutlined style={{ fontSize: '24px' }} />
            <span className="flex min-w-0 flex-col space-y-1">
              <span className="flex flex-wrap items-center gap-2">
                <span>{project.name}</span>
                <Tag color={project.color}>{project.label}</Tag>
              </span>
              <span className="text-xs text-neutral-500">{project.description}</span>
            </span>
          </a>
        ))}
      </div>
    </>
  );
};
