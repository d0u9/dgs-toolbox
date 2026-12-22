import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import vm from 'node:vm';

test('a snapshot is numbered by its revision, not its place in the list',()=>{
 const source=readFileSync(new URL('./web/common.js',import.meta.url),'utf8');
 const context=vm.createContext({});
 vm.runInContext(source.slice(source.indexOf('export function papersOf('),source.indexOf('// revisionName is')).replace(/^export /gm,''),context);
 const item={revisions:[{id:'a',paper:'a'},{id:'b',paper:'a'},{id:'c',paper:'c'},{id:'d',paper:'a'},{id:'e',paper:'c'}]};
 assert.deepEqual(['a','b','c','d','e','gone'].map(id=>context.revisionNumber(item,id)),
  ['1','1 · correction','2','1 · correction','2 · correction','']);
});
