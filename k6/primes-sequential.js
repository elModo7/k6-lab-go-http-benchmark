import http from 'k6/http';

export const options = {
    vus: Number(__ENV.VUS || 50),
    duration: __ENV.DURATION || '30s',
    discardResponseBodies: true,
    summaryTrendStats: ['avg', 'med', 'p(95)', 'p(99)', 'max'],
    thresholds: {
        http_req_failed: ['rate<0.01'],
    },
};

const baseURL = __ENV.BASE_URL || 'http://127.0.0.1:8080';
const n = Number(__ENV.N || 100000);

export default function () {
    http.get(`${baseURL}/primes/sequential?n=${n}`);
}
