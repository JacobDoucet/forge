const assert = require('node:assert/strict');
const {
    searchWorkRecords,
    selectWorkRecordById,
} = require(process.argv[2]);
const {
    searchDirectoryRecords,
    selectDirectoryRecordById,
} = require(process.argv[3]);
const {
    searchAuditRecords,
    selectAuditRecordById,
} = require(process.argv[4]);

const serviceUrl = process.argv[5];
const baseUrl = serviceUrl ?? 'https://forge-fixture.invalid';
const first = '000000000000000000000001';
const projection = { id: true, label: true, secret: true };
const searchRequest = {
    query: { labelIn: ['alpha-a', 'alpha-b', 'foreign'] },
    sort: { label: -1 },
    projection,
    limit: 1,
    skip: 1,
};

async function checkAdapter(search, selectById, route, model) {
    const record = { [model]: { id: first, label: 'alpha-a' } };
    const page = { data: [record], total: 2, skip: 1, metadata: {} };

    if (!serviceUrl) {
        global.fetch = async (url, options) => {
            assert.equal(url, baseUrl + route + '/search');
            assert.equal(options.method, 'POST');
            assert.equal(options.headers['Content-Type'], 'application/json');
            assert.deepEqual(JSON.parse(options.body), searchRequest);
            return Response.json(page);
        };
    }
    assert.deepEqual(await search({ baseUrl, ...searchRequest }), page);

    if (!serviceUrl) {
        global.fetch = async (url, options) => {
            assert.equal(url, baseUrl + route + '/id/' + first);
            assert.equal(options.method, 'POST');
            assert.deepEqual(JSON.parse(options.body), { projection });
            return Response.json(record);
        };
    }
    assert.deepEqual(await selectById({ baseUrl, id: first, projection }), record);

    if (serviceUrl) {
        await assert.rejects(
            selectById({ baseUrl, id: '000000000000000000000003', projection }),
            { name: 'ApiError', code: 'NOT_FOUND' },
        );
    }
    if (!serviceUrl || route === '/work') {
        if (!serviceUrl) {
            global.fetch = async () => new Response('UNAUTHORIZED\n', { status: 401 });
        }
        await assert.rejects(
            search({ baseUrl, query: { secretEq: 'hidden' } }),
            { name: 'ApiError', code: 'UNAUTHORIZED' },
        );
    }
}

async function main() {
    await checkAdapter(searchWorkRecords, selectWorkRecordById, '/work', 'workRecord');
    await checkAdapter(searchDirectoryRecords, selectDirectoryRecordById, '/directory', 'directoryRecord');
    await checkAuditAdapter();
    process.stdout.write(serviceUrl ? 'Mixed TypeScript clients passed over HTTP\n' : 'Mixed TypeScript read contracts verified\n');
}

async function checkAuditAdapter() {
    const populated = '000000000000000000000004';
    const arrays = { id: true, tags: true, samples: true };
    const tags = ['kept', '', 'kept'];
    const mockPost = (path, body, payload) => {
        if (serviceUrl) return;
        global.fetch = async (url, options) => {
            assert.equal(url, baseUrl + path);
            assert.equal(options.method, 'POST');
            assert.deepEqual(JSON.parse(options.body), body);
            return Response.json(payload);
        };
    };
    const request = { query: { tagsEq: 'kept' }, projection: arrays, limit: 1 };
    const expected = { data: [{ auditRecord: { id: populated, tags } }], total: 1, skip: 0, metadata: {} };
    mockPost('/audit/search', request, expected);
    assert.deepEqual(await searchAuditRecords({ baseUrl, ...request }), expected);

    for (const [id, selectedTags] of [
        [first, []],
        ['000000000000000000000002', []],
        [populated, tags],
    ]) {
        const record = { auditRecord: { id, tags: selectedTags } };
        mockPost('/audit/id/' + id, { projection: arrays }, record);
        assert.deepEqual(await selectAuditRecordById({ baseUrl, id, projection: arrays }), record);
    }
    const idOnly = { id: true };
    const unselected = { auditRecord: { id: populated } };
    mockPost('/audit/id/' + populated, { projection: idOnly }, unselected);
    assert.deepEqual(await selectAuditRecordById({ baseUrl, id: populated, projection: idOnly }), unselected);
    if (!serviceUrl) {
        global.fetch = async () => new Response('UNAUTHORIZED\n', { status: 401 });
    }
    await assert.rejects(
        searchAuditRecords({ baseUrl, query: { samplesEq: 7 } }),
        { name: 'ApiError', code: 'UNAUTHORIZED' },
    );
}

main().catch((error) => {
    process.stderr.write(error.stack + '\n');
    process.exitCode = 1;
});
