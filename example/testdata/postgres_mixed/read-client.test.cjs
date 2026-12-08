const assert = require('node:assert/strict');
const {
    searchWorkRecords,
    selectWorkRecordById,
} = require(process.argv[2]);
const {
    searchDirectoryRecords,
    selectDirectoryRecordById,
} = require(process.argv[3]);

const serviceUrl = process.argv[4];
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
    process.stdout.write(serviceUrl ? 'Mixed TypeScript clients passed over HTTP\n' : 'Mixed TypeScript read contracts verified\n');
}

main().catch((error) => {
    process.stderr.write(error.stack + '\n');
    process.exitCode = 1;
});
