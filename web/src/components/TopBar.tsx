import { useSyncStatus } from '../api/hooks';
import { relTime } from '../lib/format';
import styles from './TopBar.module.css';

export default function TopBar({ title, subtitle }: { title: string; subtitle: string }) {
  const { data } = useSyncStatus();

  const synced = Boolean(data?.finished_at);
  const syncText = synced ? `Synced ${relTime(data!.finished_at)}` : 'Never synced';

  return (
    <header className={styles.bar}>
      <div className={styles.titles}>
        <span className={styles.title}>{title}</span>
        <span className={styles.subtitle}>{subtitle}</span>
      </div>
      <div className={styles.sync}>
        <span
          className={styles.dot}
          style={{ background: synced ? 'var(--ok)' : 'var(--text-faint)' }}
        />
        {syncText}
      </div>
    </header>
  );
}
