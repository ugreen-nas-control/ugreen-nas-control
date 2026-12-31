import { expect, test } from 'bun:test';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { lint } from './workflows-policy';

const G = "github.repository == 'ugreen-nas-control/ugreen-nas-control'";
const ok = `
on: push
permissions: {}
jobs:
  a:
    if: \${{ ${G} }}
    runs-on: ubuntu-latest
    steps:
      - run: echo hi
`;

test('a guarded job with top-level permissions passes', () => {
    expect(lint('x.yml', ok)).toEqual([]);
});

test('rule 1: a job without the guard fails, checks.yml is exempt', () => {
    const bad = ok.replace(`    if: \${{ ${G} }}\n`, '');
    expect(lint('x.yml', bad).join()).toContain('job a: no repository guard');
    expect(lint('checks.yml', bad)).toEqual([]);
    expect(lint('x.yml', ok.replace(G, "github.event_name == 'push'")).length).toBe(1);
});

const target = `
on:
  pull_request_target:
permissions: {}
jobs:
  a:
    if: \${{ ${G} }}
    runs-on: ubuntu-latest
    steps:
      - env:
          BODY: \${{ github.event.issue.body }}
        run: echo "$BODY"
`;

test('rule 2: pull_request_target with env-passed text passes', () => {
    expect(lint('x.yml', target)).toEqual([]);
});

test('rule 2: checkout or inline text in pull_request_target fails; the same in a push workflow is allowed', () => {
    const checkout = target.replace('steps:\n', 'steps:\n      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1\n');
    expect(lint('x.yml', checkout).join()).toContain('actions/checkout');
    const inline = target.replace('echo "$BODY"', 'echo "${{ github.event.pull_request.title }}"');
    expect(lint('x.yml', inline).join()).toContain('inside `run:`');
    const head = target.replace('echo "$BODY"', 'git fetch ${{ github.event.pull_request.head.ref }}');
    expect(lint('x.yml', head).length).toBe(1);
    expect(lint('x.yml', checkout.replace('pull_request_target:', 'push:'))).toEqual([]);
});

test('rule 3: missing, non-empty or read-all permissions fail', () => {
    expect(lint('x.yml', ok.replace('permissions: {}\n', '')).join()).toContain('permissions');
    expect(lint('x.yml', ok.replace('permissions: {}', 'permissions: read-all')).length).toBe(1);
    expect(lint('x.yml', ok.replace('permissions: {}', 'permissions:\n  contents: read')).length).toBe(1);
});

test('rule 1: the guard must be the whole condition or the leftmost operand of a top-level &&', () => {
    const withIf = (cond: string) => ok.replace(`\${{ ${G} }}`, cond);
    expect(lint('x.yml', withIf(`\${{ ${G} && (github.event_name == 'push') }}`))).toEqual([]);
    expect(lint('x.yml', withIf(`\${{ ${G} && github.ref == 'a' || github.ref == 'b' }}`))).toHaveLength(1);
    expect(lint('x.yml', withIf(`\${{ ${G} && (github.ref == 'a' || github.ref == 'b') }}`))).toEqual([]);
    expect(lint('x.yml', withIf(`\${{ ${G} || true }}`))).toHaveLength(1);
    expect(lint('x.yml', withIf(`\${{ github.repository != 'ugreen-nas-control/ugreen-nas-control' }}`))).toHaveLength(1);
    expect(lint('x.yml', withIf(`\${{ !(${G}) }}`))).toHaveLength(1);
    expect(lint('x.yml', withIf(`\${{ true && ${G} }}`))).toHaveLength(1);
});

type Workflow = { on: Record<string, unknown>; jobs: Record<string, { uses?: string; steps?: { name?: string; run?: string }[] }> };

function workflow(name: string): Workflow {
    return Bun.YAML.parse(readFileSync(`.github/workflows/${name}.yml`, 'utf8')) as Workflow;
}

test('stable releases use a Website run to allocate the public Next number', () => {
    const release = workflow('release').jobs.pages;
    expect(release.uses).toBeUndefined();
    const deploy = release.steps?.[0]?.run;
    if (!deploy) throw new Error('Missing release deployment step');
    const mockGh = `
gh() {
    case "$1" in
        api)
            test "$4" = "repos/$GITHUB_REPOSITORY/actions/workflows/website.yml/dispatches" || return 1
            jq -e --arg sha "$GITHUB_SHA" '.ref == "main" and .inputs.ref == $sha and .return_run_details == true' >/dev/null || return 1
            printf '{"workflow_run_id":1234}'
            ;;
        run)
            test "$2" = watch && test "$3" = 1234 && test "$5" = "$GITHUB_REPOSITORY" && test "$6" = --exit-status
            ;;
        *) return 1 ;;
    esac
}
`;
    const result = Bun.spawnSync(['bash', '-c', mockGh + deploy], {
        env: {
            PATH: process.env.PATH,
            GITHUB_SHA: '0123456789abcdef0123456789abcdef01234567',
            GITHUB_REPOSITORY: 'ugreen-nas-control/ugreen-nas-control'
        }
    });
    expect(result.exitCode, result.stderr.toString()).toBe(0);
    expect(result.stdout.toString()).toContain('/actions/runs/1234');
    const website = workflow('website');
    expect(website.on.workflow_call).toBeUndefined();
    expect(website.jobs.build.steps?.find(step => step.name === 'Build the next channel')?.run).toContain('--run "$GITHUB_RUN_NUMBER"');
});

test('Pages keeps the live Next artifact when a deploy would go backward or reuse a version for different bytes', () => {
    const guard = workflow('website').jobs.deploy.steps?.find(step => step.name === 'Guard the published Next version')?.run;
    if (!guard) throw new Error('Missing Next version guard');

    const dir = mkdtempSync(join(tmpdir(), 'unc-next-pages-'));
    const served = join(dir, 'served.plg');
    const manifest = (version: string) => `<!ENTITY version   "${version}">\n`;
    const mockCurl = `
curl() {
    until [ "$1" = --output ]; do shift; done
    cp "$FIXTURE" "$2"
    printf '%s' "$HTTP_STATUS"
}
`;
    const current = '6.1.0-next.000445';
    try {
        writeFileSync(served, manifest(current));
        for (const [candidate, contents, status, exitCode] of [
            ['6.1.0-next.000032', manifest('6.1.0-next.000032'), '200', 1],
            [current, manifest(current), '200', 0],
            [current, manifest(current) + '<!-- different installer -->', '200', 1],
            ['6.1.0-next.000446', manifest('6.1.0-next.000446'), '200', 0],
            ['6.2.0-next.000001', manifest('6.2.0-next.000001'), '200', 0],
            [current, manifest(current), '404', 0],
            [current, manifest(current), '503', 1]
        ] as const) {
            const result = Bun.spawnSync(['bash', '-c', mockCurl + guard], {
                env: {
                    PATH: process.env.PATH,
                    RUNNER_TEMP: dir,
                    GITHUB_REPOSITORY: 'ugreen-nas-control/ugreen-nas-control',
                    GITHUB_RUN_ID: '123',
                    GITHUB_RUN_ATTEMPT: '1',
                    NEXT_VERSION: candidate,
                    NEXT_MANIFEST_SHA256: new Bun.CryptoHasher('sha256').update(contents).digest('hex'),
                    HTTP_STATUS: status,
                    FIXTURE: served
                }
            });
            expect(result.exitCode, `${candidate}, HTTP ${status}: ${result.stdout.toString()} ${result.stderr.toString()}`).toBe(exitCode);
        }
    } finally {
        rmSync(dir, { recursive: true, force: true });
    }
});
