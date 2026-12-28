import { Target } from 'lucide-react';
import type { Dispatch } from 'react';
import type { Action } from '../../app/state';
import common from '../common/common.module.css';

/** For every entity that can be a target: programs, procedures, tables, columns and copybooks. */
export function AnalyzeButton({ id, dispatch }: { id: string; dispatch: Dispatch<Action> }) {
  return (
    <button type="button" className={common.button} onClick={() => dispatch({ type: 'analyzeImpact', target: id })}>
      <Target size={13} aria-hidden /> Analyze impact
    </button>
  );
}
