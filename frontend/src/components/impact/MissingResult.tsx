import { Check, Copy } from 'lucide-react';
import { useEffect, useRef, useState, type Dispatch } from 'react';
import type { Action, ImpactResults } from '../../app/state';
import { impactCommand, needsNewPowerShell, SHELLS, type Shell } from '../../model/command';
import { entityOf } from '../../model/impact';
import type { Entity, ReportIndex } from '../../model/index';
import { fullName } from '../../model/search';
import common from '../common/common.module.css';
import styles from './impact.module.css';

const SHELL_NAMES: Record<Shell, string> = { bash: 'Bash', powershell: 'PowerShell' };

/** Says how to get a result that the report does not contain. The page never calculates one. */
export function MissingResult({ index, target, impacts, dispatch }: { index: ReportIndex; target: Entity | undefined; impacts: ImpactResults; dispatch: Dispatch<Action> }) {
  const [available] = impacts.byTarget.size === 1 ? impacts.byTarget.keys() : [];
  const other = available === undefined ? undefined : entityOf(index, available);
  return (
    <div className={styles.missing}>
      {target ? <Instructions key={target.id} index={index} target={target} problem={impacts.problem} /> : <NoTarget />}
      {other && (
        <p>
          This report contains the result for another target.{' '}
          <button type="button" className={common.button} onClick={() => dispatch({ type: 'analyzeImpact', target: other.id })}>
            Show {fullName(other)}
          </button>
        </p>
      )}
    </div>
  );
}

function NoTarget() {
  return (
    <>
      <h3>What do you want to change?</h3>
      <p>
        Select a program, procedure, table, column or copybook in the overview, and press <strong>Analyze impact</strong> in the inspector.
      </p>
    </>
  );
}

function Instructions({ index, target, problem }: { index: ReportIndex; target: Entity; problem: string | null }) {
  const [shell, setShell] = useState<Shell>(() => (navigator.userAgent.includes('Windows') ? 'powershell' : 'bash'));
  const [directory, setDirectory] = useState('');
  const analysis = { directory: directory || './project', projectName: index.report.project.name, target: target.id };
  const command = impactCommand(shell, analysis);
  return (
    <>
      <h3>No impact result for {fullName(target)}</h3>
      {problem !== null && <p className={styles.problem}>The stored results of the demo project cannot be used. {problem}</p>}
      <p>This report does not contain it. LegacyScope calculates it on your computer:</p>
      <div className={styles.commandHead}>
        <div className={styles.shells} role="group" aria-label="Shell">
          {SHELLS.map((value) => (
            <button key={value} type="button" aria-pressed={value === shell} onClick={() => setShell(value)}>
              {SHELL_NAMES[value]}
            </button>
          ))}
        </div>
        <label>
          Project directory
          <input type="text" value={directory} placeholder="./project" spellCheck={false} autoComplete="off" onChange={(event) => setDirectory(event.target.value)} />
        </label>
      </div>
      <Command key={command} text={command} />
      {shell === 'powershell' && needsNewPowerShell(analysis) && <p className={styles.problem}>This command needs PowerShell 7.3 or later, because older versions damage its arguments.</p>}
      <p>
        Then open the new file <code>impact.json</code> with <strong>Open report</strong>. The command does not replace an existing file.
      </p>
    </>
  );
}

function Command({ text }: { text: string }) {
  const [state, setState] = useState<'idle' | 'copied' | 'selected'>('idle');
  const code = useRef<HTMLElement>(null);
  useEffect(() => {
    if (state === 'copied') {
      const timer = setTimeout(() => setState('idle'), 2000);
      return () => clearTimeout(timer);
    }
    return undefined;
  }, [state]);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setState('copied');
    } catch {
      // Without HTTPS or permission, the user has to press the keys.
      if (code.current) {
        getSelection()?.selectAllChildren(code.current);
      }
      setState('selected');
    }
  };
  return (
    <div className={styles.command}>
      <pre>
        <code ref={code} data-testid="command">
          {text}
        </code>
      </pre>
      <button type="button" className={common.button} onClick={() => void copy()}>
        {state === 'copied' ? <Check size={13} aria-hidden /> : <Copy size={13} aria-hidden />} {state === 'copied' ? 'Copied' : 'Copy'}
      </button>
      <p role="status">{state === 'selected' && 'The command is selected. Copy it with Ctrl+C or ⌘C.'}</p>
    </div>
  );
}
