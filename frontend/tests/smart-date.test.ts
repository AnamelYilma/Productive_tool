import assert from 'node:assert/strict';
import test from 'node:test';
import { parseSmartDate } from '../src/utils/smart-date.ts';

const TODAY = '2026-12-31'; // a Thursday
const parse = (text: string, base = '', now = '10:00') => parseSmartDate(text, TODAY, base, now);
const ok = (text: string, title: string, date: string, time = '') => assert.deepEqual(parse(text), { title, date, time }, text);

test('dates and times', () => {
  ok('Call Abel tomorrow 3pm', 'Call Abel', '2027-01-01', '15:00');
  ok('tomorrow call Abel at 3:30 pm', 'call Abel', '2027-01-01', '15:30');
  ok('Call Abel tomorrow about rent', 'Call Abel about rent', '2027-01-01');
  ok('Lunch today 12pm', 'Lunch', TODAY, '12:00');
  ok('Backup today 12am', 'Backup', TODAY, '00:00');
  ok('Meeting friday at 14:30', 'Meeting', '2027-01-01', '14:30');
  ok('Meeting thursday', 'Meeting', '2027-01-07');
  ok('Meeting on Mon', 'Meeting', '2027-01-04');
  ok('Pay rent in 2 weeks', 'Pay rent', '2027-01-14');
  ok('Pay rent Jan 5', 'Pay rent', '2027-01-05');
  ok('Pay rent on 5th January 2028', 'Pay rent', '2028-01-05');
  ok('Trip dec 30', 'Trip', '2027-12-30');
  ok('Trip 2027-02-03 09:15', 'Trip', '2027-02-03', '09:15');
  ok('Visit the day after tomorrow', 'Visit', '2027-01-02');
  ok('አበበን ደውል tomorrow 3pm', 'አበበን ደውል', '2027-01-01', '15:00');
});

test('time without a date', () => {
  assert.equal(parse('Call 3pm')?.date, TODAY);
  assert.equal(parse('Call 3pm', '', '17:00')?.date, '2027-01-01');
  assert.equal(parse('Call 3pm', '2027-03-01', '17:00')?.date, '2027-03-01');
  assert.equal(parse('Call today 3pm', '', '17:00')?.date, TODAY);
});

test('ordinary titles stay as they are', () => {
  for (const text of ['Buy milk', 'Buy sun cream', 'Read John 3:16', "Friday's report", 'Call 5 people', 'I may go', 'Fix bug at 3', 'tomorrow', 'Feb 31 test', 'March plan']) {
    assert.equal(parse(text), null, text);
  }
});
