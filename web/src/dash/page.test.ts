import { expect, test } from 'bun:test';
import { answer } from '../testing/fixtures';
import { runPage } from '../testing/run';

// The Unraid dashboard tile against fixture API answers: fan cards, the drawn front with its bays, links.
test('the dashboard tile loads when entering the viewport and pauses when it leaves', async () => {
    let update = (_target: number, _visible: boolean): void => {};
    const observed: Element[] = [];
    let eligible = () => true;
    let requests = 0;
    let pending: Promise<void> | undefined;
    const written = await runPage(
        'unc-dash',
        async () => {
            await import('../features/nas/i18n');
            await import('./dash');

            expect(eligible()).toBe(false);
            expect(requests).toBe(0);
            update(0, true);
            expect(eligible()).toBe(true);
            expect(requests).toBe(1);
            await pending;

            update(1, true);
            update(0, false);
            expect(eligible()).toBe(true);
            update(1, false);
            expect(eligible()).toBe(false);
            expect(requests).toBe(1);
            update(0, true);
            update(0, true);
            expect(requests).toBe(2);
            await pending;
        },
        {
            IntersectionObserver: class {
                constructor(callback: (entries: { target: Element; isIntersecting: boolean }[]) => void) {
                    update = (index, isIntersecting) => callback([{ target: observed[index]!, isIntersecting }]);
                }
                observe(target: Element): void {
                    observed.push(target);
                }
            },
            fetch: async (url: string) => {
                requests++;
                return new Response(JSON.stringify(answer(url)));
            },
            UNCPoll: {
                awake: () => true,
                setIdle: () => undefined,
                json: async (url: string) => answer(url),
                every(load: () => Promise<void>, _ms: number, when: () => boolean) {
                    eligible = when;
                    return { poke: () => (pending = load()) };
                }
            }
        }
    );
    const text = written.join('\n');

    expect(text).toContain('unc-fantile');
    expect(text).toContain('unc-nbay');
    expect(text).toContain('data-nav="case"');
    expect(text).toContain('#unc-dash-state');
    expect(text).not.toContain('Offline');
});
