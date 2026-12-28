import { describe, expect, test } from 'vitest';
import { impactCommand, needsNewPowerShell, type Shell } from '../../src/model/command';

const command = (shell: Shell, directory: string, target = 'program:A', projectName: string | null = null) => impactCommand(shell, { directory, projectName, target });

describe('impactCommand', () => {
  test('is complete', () => {
    expect(command('bash', './project', 'column:CUSTOMERS.CREDIT_LIMIT', 'Northstar Parts')).toBe(`legacyscope impact './project' --name 'Northstar Parts' --target 'column:CUSTOMERS.CREDIT_LIMIT' --output impact.json`);
    expect(command('powershell', '.\\project', 'column:CUSTOMERS.CREDIT_LIMIT', 'Northstar Parts')).toBe(`.\\legacyscope.exe impact '.\\project' --name 'Northstar Parts' --target 'column:CUSTOMERS.CREDIT_LIMIT' --output impact.json`);
  });

  test.each<[Shell, string, string]>([
    ['bash', `a'b`, `'a'\\''b'`],
    ['bash', '$(rm -rf x) `y` "z" \\ ! *', `'$(rm -rf x) \`y\` "z" \\ ! *'`],
    ['bash', '~/my code', `~/'my code'`],
    ['bash', '~', '~'],
    ['bash', '~user', `'~user'`],
    ['bash', '-x', `'./-x'`],
    ['powershell', `a'b`, `'a''b'`],
    ['powershell', 'a\u2018b\u2019c\u201Ad\u201Be', `'a\u2018\u2018b\u2019\u2019c\u201A\u201Ad\u201B\u201Be'`],
    ['powershell', '$env:X; `y` "z" @{} %', `'$env:X; \`y\` "z" @{} %'`],
    ['powershell', '-x', `'./-x'`],
    ['powershell', 'C:\\my code\\', `'C:\\my code'`],
    ['powershell', 'C:\\', `'C:\\'`],
    ['bash', 'code\\', `'code\\'`],
  ])('quotes the directory for %s: %s', (shell, directory, expected) => {
    expect(command(shell, directory)).toBe(`${shell === 'bash' ? 'legacyscope' : '.\\legacyscope.exe'} impact ${expected} --target 'program:A' --output impact.json`);
  });

  // Only a directory can begin with the home directory.
  test.each(['~', '~/', '~/Northstar', '~/Northstar Parts', '~user', 'Northstar Parts', '$HOME'])('never changes the name or the target %s', (value) => {
    expect(command('bash', '~/my code', value, value)).toBe(`legacyscope impact ~/'my code' --name '${value}' --target '${value}' --output impact.json`);
    expect(command('powershell', '~/my code', value, value)).toBe(`.\\legacyscope.exe impact '~/my code' --name '${value}' --target '${value}' --output impact.json`);
  });

  test('quotes the target and the name', () => {
    expect(command('bash', 'p', `table:O'N`, '--x')).toBe(`legacyscope impact 'p' '--name=--x' --target 'table:O'\\''N' --output impact.json`);
    expect(command('powershell', 'p', `table:O'N`, '--x')).toBe(`.\\legacyscope.exe impact 'p' '--name=--x' --target 'table:O''N' --output impact.json`);
  });

  test('knows which arguments old versions of PowerShell damage', () => {
    const isNew = (directory: string, projectName: string | null = null, target = 'program:A') => needsNewPowerShell({ directory, projectName, target });
    expect([isNew('C:\\my code'), isNew('C:\\code\\'), isNew('C:\\my code\\'), isNew('.', 'a "b"'), isNew('.', 'my x\\'), isNew('.', null, 'table:"T"')]).toEqual([false, false, false, true, true, true]);
  });
});
