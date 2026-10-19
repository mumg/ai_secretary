// @__NO_SIDE_EFFECTS__
function ss(e) {
  const t = /* @__PURE__ */ Object.create(null);
  for (const n of e.split(",")) t[n] = 1;
  return (n) => n in t;
}
const ze = {}, Fn = [], Bt = () => {
}, Ca = () => !1, Ui = (e) => e.charCodeAt(0) === 111 && e.charCodeAt(1) === 110 && // uppercase letter
(e.charCodeAt(2) > 122 || e.charCodeAt(2) < 97), ls = (e) => e.startsWith("onUpdate:"), lt = Object.assign, as = (e, t) => {
  const n = e.indexOf(t);
  n > -1 && e.splice(n, 1);
}, md = Object.prototype.hasOwnProperty, De = (e, t) => md.call(e, t), _e = Array.isArray, Un = (e) => Fo(e) === "[object Map]", ro = (e) => Fo(e) === "[object Set]", Xs = (e) => Fo(e) === "[object Date]", Ee = (e) => typeof e == "function", Ye = (e) => typeof e == "string", kt = (e) => typeof e == "symbol", Be = (e) => e !== null && typeof e == "object", Na = (e) => (Be(e) || Ee(e)) && Ee(e.then) && Ee(e.catch), ka = Object.prototype.toString, Fo = (e) => ka.call(e), yd = (e) => Fo(e).slice(8, -1), Ta = (e) => Fo(e) === "[object Object]", us = (e) => Ye(e) && e !== "NaN" && e[0] !== "-" && "" + parseInt(e, 10) === e, vo = /* @__PURE__ */ ss(
  // the leading comma is intentional so empty string "" is also included
  ",key,ref,ref_for,ref_key,onVnodeBeforeMount,onVnodeMounted,onVnodeBeforeUpdate,onVnodeUpdated,onVnodeBeforeUnmount,onVnodeUnmounted"
), Gi = (e) => {
  const t = /* @__PURE__ */ Object.create(null);
  return ((n) => t[n] || (t[n] = e(n)));
}, _d = /-\w/g, St = Gi(
  (e) => e.replace(_d, (t) => t.slice(1).toUpperCase())
), wd = /\B([A-Z])/g, On = Gi(
  (e) => e.replace(wd, "-$1").toLowerCase()
), Yi = Gi((e) => e.charAt(0).toUpperCase() + e.slice(1)), gr = Gi(
  (e) => e ? `on${Yi(e)}` : ""
), en = (e, t) => !Object.is(e, t), fi = (e, ...t) => {
  for (let n = 0; n < e.length; n++)
    e[n](...t);
}, Ma = (e, t, n, o = !1) => {
  Object.defineProperty(e, t, {
    configurable: !0,
    enumerable: !1,
    writable: o,
    value: n
  });
}, Wi = (e) => {
  const t = parseFloat(e);
  return isNaN(t) ? e : t;
};
let Ks;
const Xi = () => Ks || (Ks = typeof globalThis < "u" ? globalThis : typeof self < "u" ? self : typeof window < "u" ? window : typeof global < "u" ? global : {});
function ot(e) {
  if (_e(e)) {
    const t = {};
    for (let n = 0; n < e.length; n++) {
      const o = e[n], i = Ye(o) ? Ed(o) : ot(o);
      if (i)
        for (const r in i)
          t[r] = i[r];
    }
    return t;
  } else if (Ye(e) || Be(e))
    return e;
}
const bd = /;(?![^(]*\))/g, xd = /:([^]+)/, Sd = /\/\*[^]*?\*\//g;
function Ed(e) {
  const t = {};
  return e.replace(Sd, "").split(bd).forEach((n) => {
    if (n) {
      const o = n.split(xd);
      o.length > 1 && (t[o[0].trim()] = o[1].trim());
    }
  }), t;
}
function Je(e) {
  let t = "";
  if (Ye(e))
    t = e;
  else if (_e(e))
    for (let n = 0; n < e.length; n++) {
      const o = Je(e[n]);
      o && (t += o + " ");
    }
  else if (Be(e))
    for (const n in e)
      e[n] && (t += n + " ");
  return t.trim();
}
function js(e) {
  if (!e) return null;
  let { class: t, style: n } = e;
  return t && !Ye(t) && (e.class = Je(t)), n && (e.style = ot(n)), e;
}
const Cd = "itemscope,allowfullscreen,formnovalidate,ismap,nomodule,novalidate,readonly", Nd = /* @__PURE__ */ ss(Cd);
function Ia(e) {
  return !!e || e === "";
}
function kd(e, t) {
  if (e.length !== t.length) return !1;
  let n = !0;
  for (let o = 0; n && o < e.length; o++)
    n = Uo(e[o], t[o]);
  return n;
}
function Uo(e, t) {
  if (e === t) return !0;
  let n = Xs(e), o = Xs(t);
  if (n || o)
    return n && o ? e.getTime() === t.getTime() : !1;
  if (n = kt(e), o = kt(t), n || o)
    return e === t;
  if (n = _e(e), o = _e(t), n || o)
    return n && o ? kd(e, t) : !1;
  if (n = Be(e), o = Be(t), n || o) {
    if (!n || !o)
      return !1;
    const i = Object.keys(e).length, r = Object.keys(t).length;
    if (i !== r)
      return !1;
    for (const s in e) {
      const l = e.hasOwnProperty(s), a = t.hasOwnProperty(s);
      if (l && !a || !l && a || !Uo(e[s], t[s]))
        return !1;
    }
  }
  return String(e) === String(t);
}
function cs(e, t) {
  return e.findIndex((n) => Uo(n, t));
}
const $a = (e) => !!(e && e.__v_isRef === !0), te = (e) => Ye(e) ? e : e == null ? "" : _e(e) || Be(e) && (e.toString === ka || !Ee(e.toString)) ? $a(e) ? te(e.value) : JSON.stringify(e, Pa, 2) : String(e), Pa = (e, t) => $a(t) ? Pa(e, t.value) : Un(t) ? {
  [`Map(${t.size})`]: [...t.entries()].reduce(
    (n, [o, i], r) => (n[vr(o, r) + " =>"] = i, n),
    {}
  )
} : ro(t) ? {
  [`Set(${t.size})`]: [...t.values()].map((n) => vr(n))
} : kt(t) ? vr(t) : Be(t) && !_e(t) && !Ta(t) ? String(t) : t, vr = (e, t = "") => {
  var n;
  return (
    // Symbol.description in es2019+ so we need to cast here to pass
    // the lib: es2016 check
    kt(e) ? `Symbol(${(n = e.description) != null ? n : t})` : e
  );
};
let it;
class Aa {
  constructor(t = !1) {
    this.detached = t, this._active = !0, this._on = 0, this.effects = [], this.cleanups = [], this._isPaused = !1, this.parent = it, !t && it && (this.index = (it.scopes || (it.scopes = [])).push(
      this
    ) - 1);
  }
  get active() {
    return this._active;
  }
  pause() {
    if (this._active) {
      this._isPaused = !0;
      let t, n;
      if (this.scopes)
        for (t = 0, n = this.scopes.length; t < n; t++)
          this.scopes[t].pause();
      for (t = 0, n = this.effects.length; t < n; t++)
        this.effects[t].pause();
    }
  }
  /**
   * Resumes the effect scope, including all child scopes and effects.
   */
  resume() {
    if (this._active && this._isPaused) {
      this._isPaused = !1;
      let t, n;
      if (this.scopes)
        for (t = 0, n = this.scopes.length; t < n; t++)
          this.scopes[t].resume();
      for (t = 0, n = this.effects.length; t < n; t++)
        this.effects[t].resume();
    }
  }
  run(t) {
    if (this._active) {
      const n = it;
      try {
        return it = this, t();
      } finally {
        it = n;
      }
    }
  }
  /**
   * This should only be called on non-detached scopes
   * @internal
   */
  on() {
    ++this._on === 1 && (this.prevScope = it, it = this);
  }
  /**
   * This should only be called on non-detached scopes
   * @internal
   */
  off() {
    this._on > 0 && --this._on === 0 && (it = this.prevScope, this.prevScope = void 0);
  }
  stop(t) {
    if (this._active) {
      this._active = !1;
      let n, o;
      for (n = 0, o = this.effects.length; n < o; n++)
        this.effects[n].stop();
      for (this.effects.length = 0, n = 0, o = this.cleanups.length; n < o; n++)
        this.cleanups[n]();
      if (this.cleanups.length = 0, this.scopes) {
        for (n = 0, o = this.scopes.length; n < o; n++)
          this.scopes[n].stop(!0);
        this.scopes.length = 0;
      }
      if (!this.detached && this.parent && !t) {
        const i = this.parent.scopes.pop();
        i && i !== this && (this.parent.scopes[this.index] = i, i.index = this.index);
      }
      this.parent = void 0;
    }
  }
}
function Da(e) {
  return new Aa(e);
}
function ds() {
  return it;
}
function hi(e, t = !1) {
  it && it.cleanups.push(e);
}
let Fe;
const mr = /* @__PURE__ */ new WeakSet();
class Oa {
  constructor(t) {
    this.fn = t, this.deps = void 0, this.depsTail = void 0, this.flags = 5, this.next = void 0, this.cleanup = void 0, this.scheduler = void 0, it && it.active && it.effects.push(this);
  }
  pause() {
    this.flags |= 64;
  }
  resume() {
    this.flags & 64 && (this.flags &= -65, mr.has(this) && (mr.delete(this), this.trigger()));
  }
  /**
   * @internal
   */
  notify() {
    this.flags & 2 && !(this.flags & 32) || this.flags & 8 || Va(this);
  }
  run() {
    if (!(this.flags & 1))
      return this.fn();
    this.flags |= 2, Zs(this), Ba(this);
    const t = Fe, n = Nt;
    Fe = this, Nt = !0;
    try {
      return this.fn();
    } finally {
      za(this), Fe = t, Nt = n, this.flags &= -3;
    }
  }
  stop() {
    if (this.flags & 1) {
      for (let t = this.deps; t; t = t.nextDep)
        ps(t);
      this.deps = this.depsTail = void 0, Zs(this), this.onStop && this.onStop(), this.flags &= -2;
    }
  }
  trigger() {
    this.flags & 64 ? mr.add(this) : this.scheduler ? this.scheduler() : this.runIfDirty();
  }
  /**
   * @internal
   */
  runIfDirty() {
    Or(this) && this.run();
  }
  get dirty() {
    return Or(this);
  }
}
let Ra = 0, mo, yo;
function Va(e, t = !1) {
  if (e.flags |= 8, t) {
    e.next = yo, yo = e;
    return;
  }
  e.next = mo, mo = e;
}
function fs() {
  Ra++;
}
function hs() {
  if (--Ra > 0)
    return;
  if (yo) {
    let t = yo;
    for (yo = void 0; t; ) {
      const n = t.next;
      t.next = void 0, t.flags &= -9, t = n;
    }
  }
  let e;
  for (; mo; ) {
    let t = mo;
    for (mo = void 0; t; ) {
      const n = t.next;
      if (t.next = void 0, t.flags &= -9, t.flags & 1)
        try {
          t.trigger();
        } catch (o) {
          e || (e = o);
        }
      t = n;
    }
  }
  if (e) throw e;
}
function Ba(e) {
  for (let t = e.deps; t; t = t.nextDep)
    t.version = -1, t.prevActiveLink = t.dep.activeLink, t.dep.activeLink = t;
}
function za(e) {
  let t, n = e.depsTail, o = n;
  for (; o; ) {
    const i = o.prevDep;
    o.version === -1 ? (o === n && (n = i), ps(o), Td(o)) : t = o, o.dep.activeLink = o.prevActiveLink, o.prevActiveLink = void 0, o = i;
  }
  e.deps = t, e.depsTail = n;
}
function Or(e) {
  for (let t = e.deps; t; t = t.nextDep)
    if (t.dep.version !== t.version || t.dep.computed && (Ha(t.dep.computed) || t.dep.version !== t.version))
      return !0;
  return !!e._dirty;
}
function Ha(e) {
  if (e.flags & 4 && !(e.flags & 16) || (e.flags &= -17, e.globalVersion === ko) || (e.globalVersion = ko, !e.isSSR && e.flags & 128 && (!e.deps && !e._dirty || !Or(e))))
    return;
  e.flags |= 2;
  const t = e.dep, n = Fe, o = Nt;
  Fe = e, Nt = !0;
  try {
    Ba(e);
    const i = e.fn(e._value);
    (t.version === 0 || en(i, e._value)) && (e.flags |= 128, e._value = i, t.version++);
  } catch (i) {
    throw t.version++, i;
  } finally {
    Fe = n, Nt = o, za(e), e.flags &= -3;
  }
}
function ps(e, t = !1) {
  const { dep: n, prevSub: o, nextSub: i } = e;
  if (o && (o.nextSub = i, e.prevSub = void 0), i && (i.prevSub = o, e.nextSub = void 0), n.subs === e && (n.subs = o, !o && n.computed)) {
    n.computed.flags &= -5;
    for (let r = n.computed.deps; r; r = r.nextDep)
      ps(r, !0);
  }
  !t && !--n.sc && n.map && n.map.delete(n.key);
}
function Td(e) {
  const { prevDep: t, nextDep: n } = e;
  t && (t.nextDep = n, e.prevDep = void 0), n && (n.prevDep = t, e.nextDep = void 0);
}
let Nt = !0;
const La = [];
function nn() {
  La.push(Nt), Nt = !1;
}
function on() {
  const e = La.pop();
  Nt = e === void 0 ? !0 : e;
}
function Zs(e) {
  const { cleanup: t } = e;
  if (e.cleanup = void 0, t) {
    const n = Fe;
    Fe = void 0;
    try {
      t();
    } finally {
      Fe = n;
    }
  }
}
let ko = 0;
class Md {
  constructor(t, n) {
    this.sub = t, this.dep = n, this.version = n.version, this.nextDep = this.prevDep = this.nextSub = this.prevSub = this.prevActiveLink = void 0;
  }
}
class Ki {
  // TODO isolatedDeclarations "__v_skip"
  constructor(t) {
    this.computed = t, this.version = 0, this.activeLink = void 0, this.subs = void 0, this.map = void 0, this.key = void 0, this.sc = 0, this.__v_skip = !0;
  }
  track(t) {
    if (!Fe || !Nt || Fe === this.computed)
      return;
    let n = this.activeLink;
    if (n === void 0 || n.sub !== Fe)
      n = this.activeLink = new Md(Fe, this), Fe.deps ? (n.prevDep = Fe.depsTail, Fe.depsTail.nextDep = n, Fe.depsTail = n) : Fe.deps = Fe.depsTail = n, Fa(n);
    else if (n.version === -1 && (n.version = this.version, n.nextDep)) {
      const o = n.nextDep;
      o.prevDep = n.prevDep, n.prevDep && (n.prevDep.nextDep = o), n.prevDep = Fe.depsTail, n.nextDep = void 0, Fe.depsTail.nextDep = n, Fe.depsTail = n, Fe.deps === n && (Fe.deps = o);
    }
    return n;
  }
  trigger(t) {
    this.version++, ko++, this.notify(t);
  }
  notify(t) {
    fs();
    try {
      for (let n = this.subs; n; n = n.prevSub)
        n.sub.notify() && n.sub.dep.notify();
    } finally {
      hs();
    }
  }
}
function Fa(e) {
  if (e.dep.sc++, e.sub.flags & 4) {
    const t = e.dep.computed;
    if (t && !e.dep.subs) {
      t.flags |= 20;
      for (let o = t.deps; o; o = o.nextDep)
        Fa(o);
    }
    const n = e.dep.subs;
    n !== e && (e.prevSub = n, n && (n.nextSub = e)), e.dep.subs = e;
  }
}
const Si = /* @__PURE__ */ new WeakMap(), Tn = /* @__PURE__ */ Symbol(
  ""
), Rr = /* @__PURE__ */ Symbol(
  ""
), To = /* @__PURE__ */ Symbol(
  ""
);
function rt(e, t, n) {
  if (Nt && Fe) {
    let o = Si.get(e);
    o || Si.set(e, o = /* @__PURE__ */ new Map());
    let i = o.get(n);
    i || (o.set(n, i = new Ki()), i.map = o, i.key = n), i.track();
  }
}
function jt(e, t, n, o, i, r) {
  const s = Si.get(e);
  if (!s) {
    ko++;
    return;
  }
  const l = (a) => {
    a && a.trigger();
  };
  if (fs(), t === "clear")
    s.forEach(l);
  else {
    const a = _e(e), u = a && us(n);
    if (a && n === "length") {
      const c = Number(o);
      s.forEach((d, v) => {
        (v === "length" || v === To || !kt(v) && v >= c) && l(d);
      });
    } else
      switch ((n !== void 0 || s.has(void 0)) && l(s.get(n)), u && l(s.get(To)), t) {
        case "add":
          a ? u && l(s.get("length")) : (l(s.get(Tn)), Un(e) && l(s.get(Rr)));
          break;
        case "delete":
          a || (l(s.get(Tn)), Un(e) && l(s.get(Rr)));
          break;
        case "set":
          Un(e) && l(s.get(Tn));
          break;
      }
  }
  hs();
}
function Id(e, t) {
  const n = Si.get(e);
  return n && n.get(t);
}
function Vn(e) {
  const t = Pe(e);
  return t === e ? t : (rt(t, "iterate", To), bt(e) ? t : t.map(tt));
}
function ji(e) {
  return rt(e = Pe(e), "iterate", To), e;
}
const $d = {
  __proto__: null,
  [Symbol.iterator]() {
    return yr(this, Symbol.iterator, tt);
  },
  concat(...e) {
    return Vn(this).concat(
      ...e.map((t) => _e(t) ? Vn(t) : t)
    );
  },
  entries() {
    return yr(this, "entries", (e) => (e[1] = tt(e[1]), e));
  },
  every(e, t) {
    return Wt(this, "every", e, t, void 0, arguments);
  },
  filter(e, t) {
    return Wt(this, "filter", e, t, (n) => n.map(tt), arguments);
  },
  find(e, t) {
    return Wt(this, "find", e, t, tt, arguments);
  },
  findIndex(e, t) {
    return Wt(this, "findIndex", e, t, void 0, arguments);
  },
  findLast(e, t) {
    return Wt(this, "findLast", e, t, tt, arguments);
  },
  findLastIndex(e, t) {
    return Wt(this, "findLastIndex", e, t, void 0, arguments);
  },
  // flat, flatMap could benefit from ARRAY_ITERATE but are not straight-forward to implement
  forEach(e, t) {
    return Wt(this, "forEach", e, t, void 0, arguments);
  },
  includes(...e) {
    return _r(this, "includes", e);
  },
  indexOf(...e) {
    return _r(this, "indexOf", e);
  },
  join(e) {
    return Vn(this).join(e);
  },
  // keys() iterator only reads `length`, no optimization required
  lastIndexOf(...e) {
    return _r(this, "lastIndexOf", e);
  },
  map(e, t) {
    return Wt(this, "map", e, t, void 0, arguments);
  },
  pop() {
    return lo(this, "pop");
  },
  push(...e) {
    return lo(this, "push", e);
  },
  reduce(e, ...t) {
    return qs(this, "reduce", e, t);
  },
  reduceRight(e, ...t) {
    return qs(this, "reduceRight", e, t);
  },
  shift() {
    return lo(this, "shift");
  },
  // slice could use ARRAY_ITERATE but also seems to beg for range tracking
  some(e, t) {
    return Wt(this, "some", e, t, void 0, arguments);
  },
  splice(...e) {
    return lo(this, "splice", e);
  },
  toReversed() {
    return Vn(this).toReversed();
  },
  toSorted(e) {
    return Vn(this).toSorted(e);
  },
  toSpliced(...e) {
    return Vn(this).toSpliced(...e);
  },
  unshift(...e) {
    return lo(this, "unshift", e);
  },
  values() {
    return yr(this, "values", tt);
  }
};
function yr(e, t, n) {
  const o = ji(e), i = o[t]();
  return o !== e && !bt(e) && (i._next = i.next, i.next = () => {
    const r = i._next();
    return r.done || (r.value = n(r.value)), r;
  }), i;
}
const Pd = Array.prototype;
function Wt(e, t, n, o, i, r) {
  const s = ji(e), l = s !== e && !bt(e), a = s[t];
  if (a !== Pd[t]) {
    const d = a.apply(e, r);
    return l ? tt(d) : d;
  }
  let u = n;
  s !== e && (l ? u = function(d, v) {
    return n.call(this, tt(d), v, e);
  } : n.length > 2 && (u = function(d, v) {
    return n.call(this, d, v, e);
  }));
  const c = a.call(s, u, o);
  return l && i ? i(c) : c;
}
function qs(e, t, n, o) {
  const i = ji(e);
  let r = n;
  return i !== e && (bt(e) ? n.length > 3 && (r = function(s, l, a) {
    return n.call(this, s, l, a, e);
  }) : r = function(s, l, a) {
    return n.call(this, s, tt(l), a, e);
  }), i[t](r, ...o);
}
function _r(e, t, n) {
  const o = Pe(e);
  rt(o, "iterate", To);
  const i = o[t](...n);
  return (i === -1 || i === !1) && ms(n[0]) ? (n[0] = Pe(n[0]), o[t](...n)) : i;
}
function lo(e, t, n = []) {
  nn(), fs();
  const o = Pe(e)[t].apply(e, n);
  return hs(), on(), o;
}
const Ad = /* @__PURE__ */ ss("__proto__,__v_isRef,__isVue"), Ua = new Set(
  /* @__PURE__ */ Object.getOwnPropertyNames(Symbol).filter((e) => e !== "arguments" && e !== "caller").map((e) => Symbol[e]).filter(kt)
);
function Dd(e) {
  kt(e) || (e = String(e));
  const t = Pe(this);
  return rt(t, "has", e), t.hasOwnProperty(e);
}
class Ga {
  constructor(t = !1, n = !1) {
    this._isReadonly = t, this._isShallow = n;
  }
  get(t, n, o) {
    if (n === "__v_skip") return t.__v_skip;
    const i = this._isReadonly, r = this._isShallow;
    if (n === "__v_isReactive")
      return !i;
    if (n === "__v_isReadonly")
      return i;
    if (n === "__v_isShallow")
      return r;
    if (n === "__v_raw")
      return o === (i ? r ? Gd : Ka : r ? Xa : Wa).get(t) || // receiver is not the reactive proxy, but has the same prototype
      // this means the receiver is a user proxy of the reactive proxy
      Object.getPrototypeOf(t) === Object.getPrototypeOf(o) ? t : void 0;
    const s = _e(t);
    if (!i) {
      let a;
      if (s && (a = $d[n]))
        return a;
      if (n === "hasOwnProperty")
        return Dd;
    }
    const l = Reflect.get(
      t,
      n,
      // if this is a proxy wrapping a ref, return methods using the raw ref
      // as receiver so that we don't have to call `toRaw` on the ref in all
      // its class methods
      Xe(t) ? t : o
    );
    if ((kt(n) ? Ua.has(n) : Ad(n)) || (i || rt(t, "get", n), r))
      return l;
    if (Xe(l)) {
      const a = s && us(n) ? l : l.value;
      return i && Be(a) ? Ei(a) : a;
    }
    return Be(l) ? i ? Ei(l) : Zi(l) : l;
  }
}
class Ya extends Ga {
  constructor(t = !1) {
    super(!1, t);
  }
  set(t, n, o, i) {
    let r = t[n];
    if (!this._isShallow) {
      const a = gn(r);
      if (!bt(o) && !gn(o) && (r = Pe(r), o = Pe(o)), !_e(t) && Xe(r) && !Xe(o))
        return a || (r.value = o), !0;
    }
    const s = _e(t) && us(n) ? Number(n) < t.length : De(t, n), l = Reflect.set(
      t,
      n,
      o,
      Xe(t) ? t : i
    );
    return t === Pe(i) && (s ? en(o, r) && jt(t, "set", n, o) : jt(t, "add", n, o)), l;
  }
  deleteProperty(t, n) {
    const o = De(t, n);
    t[n];
    const i = Reflect.deleteProperty(t, n);
    return i && o && jt(t, "delete", n, void 0), i;
  }
  has(t, n) {
    const o = Reflect.has(t, n);
    return (!kt(n) || !Ua.has(n)) && rt(t, "has", n), o;
  }
  ownKeys(t) {
    return rt(
      t,
      "iterate",
      _e(t) ? "length" : Tn
    ), Reflect.ownKeys(t);
  }
}
class Od extends Ga {
  constructor(t = !1) {
    super(!0, t);
  }
  set(t, n) {
    return !0;
  }
  deleteProperty(t, n) {
    return !0;
  }
}
const Rd = /* @__PURE__ */ new Ya(), Vd = /* @__PURE__ */ new Od(), Bd = /* @__PURE__ */ new Ya(!0);
const Vr = (e) => e, Jo = (e) => Reflect.getPrototypeOf(e);
function zd(e, t, n) {
  return function(...o) {
    const i = this.__v_raw, r = Pe(i), s = Un(r), l = e === "entries" || e === Symbol.iterator && s, a = e === "keys" && s, u = i[e](...o), c = n ? Vr : t ? Ci : tt;
    return !t && rt(
      r,
      "iterate",
      a ? Rr : Tn
    ), {
      // iterator protocol
      next() {
        const { value: d, done: v } = u.next();
        return v ? { value: d, done: v } : {
          value: l ? [c(d[0]), c(d[1])] : c(d),
          done: v
        };
      },
      // iterable protocol
      [Symbol.iterator]() {
        return this;
      }
    };
  };
}
function Qo(e) {
  return function(...t) {
    return e === "delete" ? !1 : e === "clear" ? void 0 : this;
  };
}
function Hd(e, t) {
  const n = {
    get(i) {
      const r = this.__v_raw, s = Pe(r), l = Pe(i);
      e || (en(i, l) && rt(s, "get", i), rt(s, "get", l));
      const { has: a } = Jo(s), u = t ? Vr : e ? Ci : tt;
      if (a.call(s, i))
        return u(r.get(i));
      if (a.call(s, l))
        return u(r.get(l));
      r !== s && r.get(i);
    },
    get size() {
      const i = this.__v_raw;
      return !e && rt(Pe(i), "iterate", Tn), i.size;
    },
    has(i) {
      const r = this.__v_raw, s = Pe(r), l = Pe(i);
      return e || (en(i, l) && rt(s, "has", i), rt(s, "has", l)), i === l ? r.has(i) : r.has(i) || r.has(l);
    },
    forEach(i, r) {
      const s = this, l = s.__v_raw, a = Pe(l), u = t ? Vr : e ? Ci : tt;
      return !e && rt(a, "iterate", Tn), l.forEach((c, d) => i.call(r, u(c), u(d), s));
    }
  };
  return lt(
    n,
    e ? {
      add: Qo("add"),
      set: Qo("set"),
      delete: Qo("delete"),
      clear: Qo("clear")
    } : {
      add(i) {
        !t && !bt(i) && !gn(i) && (i = Pe(i));
        const r = Pe(this);
        return Jo(r).has.call(r, i) || (r.add(i), jt(r, "add", i, i)), this;
      },
      set(i, r) {
        !t && !bt(r) && !gn(r) && (r = Pe(r));
        const s = Pe(this), { has: l, get: a } = Jo(s);
        let u = l.call(s, i);
        u || (i = Pe(i), u = l.call(s, i));
        const c = a.call(s, i);
        return s.set(i, r), u ? en(r, c) && jt(s, "set", i, r) : jt(s, "add", i, r), this;
      },
      delete(i) {
        const r = Pe(this), { has: s, get: l } = Jo(r);
        let a = s.call(r, i);
        a || (i = Pe(i), a = s.call(r, i)), l && l.call(r, i);
        const u = r.delete(i);
        return a && jt(r, "delete", i, void 0), u;
      },
      clear() {
        const i = Pe(this), r = i.size !== 0, s = i.clear();
        return r && jt(
          i,
          "clear",
          void 0,
          void 0
        ), s;
      }
    }
  ), [
    "keys",
    "values",
    "entries",
    Symbol.iterator
  ].forEach((i) => {
    n[i] = zd(i, e, t);
  }), n;
}
function gs(e, t) {
  const n = Hd(e, t);
  return (o, i, r) => i === "__v_isReactive" ? !e : i === "__v_isReadonly" ? e : i === "__v_raw" ? o : Reflect.get(
    De(n, i) && i in o ? n : o,
    i,
    r
  );
}
const Ld = {
  get: /* @__PURE__ */ gs(!1, !1)
}, Fd = {
  get: /* @__PURE__ */ gs(!1, !0)
}, Ud = {
  get: /* @__PURE__ */ gs(!0, !1)
};
const Wa = /* @__PURE__ */ new WeakMap(), Xa = /* @__PURE__ */ new WeakMap(), Ka = /* @__PURE__ */ new WeakMap(), Gd = /* @__PURE__ */ new WeakMap();
function Yd(e) {
  switch (e) {
    case "Object":
    case "Array":
      return 1;
    case "Map":
    case "Set":
    case "WeakMap":
    case "WeakSet":
      return 2;
    default:
      return 0;
  }
}
function Wd(e) {
  return e.__v_skip || !Object.isExtensible(e) ? 0 : Yd(yd(e));
}
function Zi(e) {
  return gn(e) ? e : vs(
    e,
    !1,
    Rd,
    Ld,
    Wa
  );
}
function Xd(e) {
  return vs(
    e,
    !1,
    Bd,
    Fd,
    Xa
  );
}
function Ei(e) {
  return vs(
    e,
    !0,
    Vd,
    Ud,
    Ka
  );
}
function vs(e, t, n, o, i) {
  if (!Be(e) || e.__v_raw && !(t && e.__v_isReactive))
    return e;
  const r = Wd(e);
  if (r === 0)
    return e;
  const s = i.get(e);
  if (s)
    return s;
  const l = new Proxy(
    e,
    r === 2 ? o : n
  );
  return i.set(e, l), l;
}
function Gn(e) {
  return gn(e) ? Gn(e.__v_raw) : !!(e && e.__v_isReactive);
}
function gn(e) {
  return !!(e && e.__v_isReadonly);
}
function bt(e) {
  return !!(e && e.__v_isShallow);
}
function ms(e) {
  return e ? !!e.__v_raw : !1;
}
function Pe(e) {
  const t = e && e.__v_raw;
  return t ? Pe(t) : e;
}
function _o(e) {
  return !De(e, "__v_skip") && Object.isExtensible(e) && Ma(e, "__v_skip", !0), e;
}
const tt = (e) => Be(e) ? Zi(e) : e, Ci = (e) => Be(e) ? Ei(e) : e;
function Xe(e) {
  return e ? e.__v_isRef === !0 : !1;
}
function ye(e) {
  return ja(e, !1);
}
function pn(e) {
  return ja(e, !0);
}
function ja(e, t) {
  return Xe(e) ? e : new Kd(e, t);
}
class Kd {
  constructor(t, n) {
    this.dep = new Ki(), this.__v_isRef = !0, this.__v_isShallow = !1, this._rawValue = n ? t : Pe(t), this._value = n ? t : tt(t), this.__v_isShallow = n;
  }
  get value() {
    return this.dep.track(), this._value;
  }
  set value(t) {
    const n = this._rawValue, o = this.__v_isShallow || bt(t) || gn(t);
    t = o ? t : Pe(t), en(t, n) && (this._rawValue = t, this._value = o ? t : tt(t), this.dep.trigger());
  }
}
function se(e) {
  return Xe(e) ? e.value : e;
}
function Te(e) {
  return Ee(e) ? e() : se(e);
}
const jd = {
  get: (e, t, n) => t === "__v_raw" ? e : se(Reflect.get(e, t, n)),
  set: (e, t, n, o) => {
    const i = e[t];
    return Xe(i) && !Xe(n) ? (i.value = n, !0) : Reflect.set(e, t, n, o);
  }
};
function Za(e) {
  return Gn(e) ? e : new Proxy(e, jd);
}
class Zd {
  constructor(t) {
    this.__v_isRef = !0, this._value = void 0;
    const n = this.dep = new Ki(), { get: o, set: i } = t(n.track.bind(n), n.trigger.bind(n));
    this._get = o, this._set = i;
  }
  get value() {
    return this._value = this._get();
  }
  set value(t) {
    this._set(t);
  }
}
function qd(e) {
  return new Zd(e);
}
function Jd(e) {
  const t = _e(e) ? new Array(e.length) : {};
  for (const n in e)
    t[n] = qa(e, n);
  return t;
}
class Qd {
  constructor(t, n, o) {
    this._object = t, this._key = n, this._defaultValue = o, this.__v_isRef = !0, this._value = void 0;
  }
  get value() {
    const t = this._object[this._key];
    return this._value = t === void 0 ? this._defaultValue : t;
  }
  set value(t) {
    this._object[this._key] = t;
  }
  get dep() {
    return Id(Pe(this._object), this._key);
  }
}
class ef {
  constructor(t) {
    this._getter = t, this.__v_isRef = !0, this.__v_isReadonly = !0, this._value = void 0;
  }
  get value() {
    return this._value = this._getter();
  }
}
function Re(e, t, n) {
  return Xe(e) ? e : Ee(e) ? new ef(e) : Be(e) && arguments.length > 1 ? qa(e, t, n) : ye(e);
}
function qa(e, t, n) {
  const o = e[t];
  return Xe(o) ? o : new Qd(e, t, n);
}
class tf {
  constructor(t, n, o) {
    this.fn = t, this.setter = n, this._value = void 0, this.dep = new Ki(this), this.__v_isRef = !0, this.deps = void 0, this.depsTail = void 0, this.flags = 16, this.globalVersion = ko - 1, this.next = void 0, this.effect = this, this.__v_isReadonly = !n, this.isSSR = o;
  }
  /**
   * @internal
   */
  notify() {
    if (this.flags |= 16, !(this.flags & 8) && // avoid infinite self recursion
    Fe !== this)
      return Va(this, !0), !0;
  }
  get value() {
    const t = this.dep.track();
    return Ha(this), t && (t.version = this.dep.version), this._value;
  }
  set value(t) {
    this.setter && this.setter(t);
  }
}
function nf(e, t, n = !1) {
  let o, i;
  return Ee(e) ? o = e : (o = e.get, i = e.set), new tf(o, i, n);
}
const ei = {}, Ni = /* @__PURE__ */ new WeakMap();
let En;
function of(e, t = !1, n = En) {
  if (n) {
    let o = Ni.get(n);
    o || Ni.set(n, o = []), o.push(e);
  }
}
function rf(e, t, n = ze) {
  const { immediate: o, deep: i, once: r, scheduler: s, augmentJob: l, call: a } = n, u = (N) => i ? N : bt(N) || i === !1 || i === 0 ? Zt(N, 1) : Zt(N);
  let c, d, v, y, k = !1, C = !1;
  if (Xe(e) ? (d = () => e.value, k = bt(e)) : Gn(e) ? (d = () => u(e), k = !0) : _e(e) ? (C = !0, k = e.some((N) => Gn(N) || bt(N)), d = () => e.map((N) => {
    if (Xe(N))
      return N.value;
    if (Gn(N))
      return u(N);
    if (Ee(N))
      return a ? a(N, 2) : N();
  })) : Ee(e) ? t ? d = a ? () => a(e, 2) : e : d = () => {
    if (v) {
      nn();
      try {
        v();
      } finally {
        on();
      }
    }
    const N = En;
    En = c;
    try {
      return a ? a(e, 3, [y]) : e(y);
    } finally {
      En = N;
    }
  } : d = Bt, t && i) {
    const N = d, Y = i === !0 ? 1 / 0 : i;
    d = () => Zt(N(), Y);
  }
  const I = ds(), $ = () => {
    c.stop(), I && I.active && as(I.effects, c);
  };
  if (r && t) {
    const N = t;
    t = (...Y) => {
      N(...Y), $();
    };
  }
  let V = C ? new Array(e.length).fill(ei) : ei;
  const S = (N) => {
    if (!(!(c.flags & 1) || !c.dirty && !N))
      if (t) {
        const Y = c.run();
        if (i || k || (C ? Y.some((Z, q) => en(Z, V[q])) : en(Y, V))) {
          v && v();
          const Z = En;
          En = c;
          try {
            const q = [
              Y,
              // pass undefined as the old value when it's changed for the first time
              V === ei ? void 0 : C && V[0] === ei ? [] : V,
              y
            ];
            V = Y, a ? a(t, 3, q) : (
              // @ts-expect-error
              t(...q)
            );
          } finally {
            En = Z;
          }
        }
      } else
        c.run();
  };
  return l && l(S), c = new Oa(d), c.scheduler = s ? () => s(S, !1) : S, y = (N) => of(N, !1, c), v = c.onStop = () => {
    const N = Ni.get(c);
    if (N) {
      if (a)
        a(N, 4);
      else
        for (const Y of N) Y();
      Ni.delete(c);
    }
  }, t ? o ? S(!0) : V = c.run() : s ? s(S.bind(null, !0), !0) : c.run(), $.pause = c.pause.bind(c), $.resume = c.resume.bind(c), $.stop = $, $;
}
function Zt(e, t = 1 / 0, n) {
  if (t <= 0 || !Be(e) || e.__v_skip || (n = n || /* @__PURE__ */ new Map(), (n.get(e) || 0) >= t))
    return e;
  if (n.set(e, t), t--, Xe(e))
    Zt(e.value, t, n);
  else if (_e(e))
    for (let o = 0; o < e.length; o++)
      Zt(e[o], t, n);
  else if (ro(e) || Un(e))
    e.forEach((o) => {
      Zt(o, t, n);
    });
  else if (Ta(e)) {
    for (const o in e)
      Zt(e[o], t, n);
    for (const o of Object.getOwnPropertySymbols(e))
      Object.prototype.propertyIsEnumerable.call(e, o) && Zt(e[o], t, n);
  }
  return e;
}
function Go(e, t, n, o) {
  try {
    return o ? e(...o) : e();
  } catch (i) {
    qi(i, t, n);
  }
}
function Lt(e, t, n, o) {
  if (Ee(e)) {
    const i = Go(e, t, n, o);
    return i && Na(i) && i.catch((r) => {
      qi(r, t, n);
    }), i;
  }
  if (_e(e)) {
    const i = [];
    for (let r = 0; r < e.length; r++)
      i.push(Lt(e[r], t, n, o));
    return i;
  }
}
function qi(e, t, n, o = !0) {
  const i = t ? t.vnode : null, { errorHandler: r, throwUnhandledErrorInProduction: s } = t && t.appContext.config || ze;
  if (t) {
    let l = t.parent;
    const a = t.proxy, u = `https://vuejs.org/error-reference/#runtime-${n}`;
    for (; l; ) {
      const c = l.ec;
      if (c) {
        for (let d = 0; d < c.length; d++)
          if (c[d](e, a, u) === !1)
            return;
      }
      l = l.parent;
    }
    if (r) {
      nn(), Go(r, null, 10, [
        e,
        a,
        u
      ]), on();
      return;
    }
  }
  sf(e, n, i, o, s);
}
function sf(e, t, n, o = !0, i = !1) {
  if (i)
    throw e;
  console.error(e);
}
const ht = [];
let At = -1;
const Yn = [];
let cn = null, Hn = 0;
const Ja = /* @__PURE__ */ Promise.resolve();
let ki = null;
function xt(e) {
  const t = ki || Ja;
  return e ? t.then(this ? e.bind(this) : e) : t;
}
function lf(e) {
  let t = At + 1, n = ht.length;
  for (; t < n; ) {
    const o = t + n >>> 1, i = ht[o], r = Mo(i);
    r < e || r === e && i.flags & 2 ? t = o + 1 : n = o;
  }
  return t;
}
function ys(e) {
  if (!(e.flags & 1)) {
    const t = Mo(e), n = ht[ht.length - 1];
    !n || // fast path when the job id is larger than the tail
    !(e.flags & 2) && t >= Mo(n) ? ht.push(e) : ht.splice(lf(t), 0, e), e.flags |= 1, Qa();
  }
}
function Qa() {
  ki || (ki = Ja.then(tu));
}
function af(e) {
  _e(e) ? Yn.push(...e) : cn && e.id === -1 ? cn.splice(Hn + 1, 0, e) : e.flags & 1 || (Yn.push(e), e.flags |= 1), Qa();
}
function Js(e, t, n = At + 1) {
  for (; n < ht.length; n++) {
    const o = ht[n];
    if (o && o.flags & 2) {
      if (e && o.id !== e.uid)
        continue;
      ht.splice(n, 1), n--, o.flags & 4 && (o.flags &= -2), o(), o.flags & 4 || (o.flags &= -2);
    }
  }
}
function eu(e) {
  if (Yn.length) {
    const t = [...new Set(Yn)].sort(
      (n, o) => Mo(n) - Mo(o)
    );
    if (Yn.length = 0, cn) {
      cn.push(...t);
      return;
    }
    for (cn = t, Hn = 0; Hn < cn.length; Hn++) {
      const n = cn[Hn];
      n.flags & 4 && (n.flags &= -2), n.flags & 8 || n(), n.flags &= -2;
    }
    cn = null, Hn = 0;
  }
}
const Mo = (e) => e.id == null ? e.flags & 2 ? -1 : 1 / 0 : e.id;
function tu(e) {
  try {
    for (At = 0; At < ht.length; At++) {
      const t = ht[At];
      t && !(t.flags & 8) && (t.flags & 4 && (t.flags &= -2), Go(
        t,
        t.i,
        t.i ? 15 : 14
      ), t.flags & 4 || (t.flags &= -2));
    }
  } finally {
    for (; At < ht.length; At++) {
      const t = ht[At];
      t && (t.flags &= -2);
    }
    At = -1, ht.length = 0, eu(), ki = null, (ht.length || Yn.length) && tu();
  }
}
let nt = null, nu = null;
function Ti(e) {
  const t = nt;
  return nt = e, nu = e && e.type.__scopeId || null, t;
}
function _t(e, t = nt, n) {
  if (!t || e._n)
    return e;
  const o = (...i) => {
    o._d && $i(-1);
    const r = Ti(t);
    let s;
    try {
      s = e(...i);
    } finally {
      Ti(r), o._d && $i(1);
    }
    return s;
  };
  return o._n = !0, o._c = !0, o._d = !0, o;
}
function qe(e, t) {
  if (nt === null)
    return e;
  const n = nr(nt), o = e.dirs || (e.dirs = []);
  for (let i = 0; i < t.length; i++) {
    let [r, s, l, a = ze] = t[i];
    r && (Ee(r) && (r = {
      mounted: r,
      updated: r
    }), r.deep && Zt(s), o.push({
      dir: r,
      instance: n,
      value: s,
      oldValue: void 0,
      arg: l,
      modifiers: a
    }));
  }
  return e;
}
function bn(e, t, n, o) {
  const i = e.dirs, r = t && t.dirs;
  for (let s = 0; s < i.length; s++) {
    const l = i[s];
    r && (l.oldValue = r[s].value);
    let a = l.dir[o];
    a && (nn(), Lt(a, n, 8, [
      e.el,
      l,
      e,
      t
    ]), on());
  }
}
const ou = /* @__PURE__ */ Symbol("_vte"), uf = (e) => e.__isTeleport, wo = (e) => e && (e.disabled || e.disabled === ""), Qs = (e) => e && (e.defer || e.defer === ""), el = (e) => typeof SVGElement < "u" && e instanceof SVGElement, tl = (e) => typeof MathMLElement == "function" && e instanceof MathMLElement, Br = (e, t) => {
  const n = e && e.to;
  return Ye(n) ? t ? t(n) : null : n;
}, iu = {
  name: "Teleport",
  __isTeleport: !0,
  process(e, t, n, o, i, r, s, l, a, u) {
    const {
      mc: c,
      pc: d,
      pbc: v,
      o: { insert: y, querySelector: k, createText: C, createComment: I }
    } = u, $ = wo(t.props);
    let { shapeFlag: V, children: S, dynamicChildren: N } = t;
    if (e == null) {
      const Y = t.el = C(""), Z = t.anchor = C("");
      y(Y, n, o), y(Z, n, o);
      const q = (oe, J) => {
        V & 16 && c(
          S,
          oe,
          J,
          i,
          r,
          s,
          l,
          a
        );
      }, X = () => {
        const oe = t.target = Br(t.props, k), J = ru(oe, t, C, y);
        oe && (s !== "svg" && el(oe) ? s = "svg" : s !== "mathml" && tl(oe) && (s = "mathml"), i && i.isCE && (i.ce._teleportTargets || (i.ce._teleportTargets = /* @__PURE__ */ new Set())).add(oe), $ || (q(oe, J), pi(t, !1)));
      };
      $ && (q(n, Z), pi(t, !0)), Qs(t.props) ? (t.el.__isMounted = !1, ft(() => {
        X(), delete t.el.__isMounted;
      }, r)) : X();
    } else {
      if (Qs(t.props) && e.el.__isMounted === !1) {
        ft(() => {
          iu.process(
            e,
            t,
            n,
            o,
            i,
            r,
            s,
            l,
            a,
            u
          );
        }, r);
        return;
      }
      t.el = e.el, t.targetStart = e.targetStart;
      const Y = t.anchor = e.anchor, Z = t.target = e.target, q = t.targetAnchor = e.targetAnchor, X = wo(e.props), oe = X ? n : Z, J = X ? Y : q;
      if (s === "svg" || el(Z) ? s = "svg" : (s === "mathml" || tl(Z)) && (s = "mathml"), N ? (v(
        e.dynamicChildren,
        N,
        oe,
        i,
        r,
        s,
        l
      ), Ss(e, t, !0)) : a || d(
        e,
        t,
        oe,
        J,
        i,
        r,
        s,
        l,
        !1
      ), $)
        X ? t.props && e.props && t.props.to !== e.props.to && (t.props.to = e.props.to) : ti(
          t,
          n,
          Y,
          u,
          1
        );
      else if ((t.props && t.props.to) !== (e.props && e.props.to)) {
        const W = t.target = Br(
          t.props,
          k
        );
        W && ti(
          t,
          W,
          null,
          u,
          0
        );
      } else X && ti(
        t,
        Z,
        q,
        u,
        1
      );
      pi(t, $);
    }
  },
  remove(e, t, n, { um: o, o: { remove: i } }, r) {
    const {
      shapeFlag: s,
      children: l,
      anchor: a,
      targetStart: u,
      targetAnchor: c,
      target: d,
      props: v
    } = e;
    if (d && (i(u), i(c)), r && i(a), s & 16) {
      const y = r || !wo(v);
      for (let k = 0; k < l.length; k++) {
        const C = l[k];
        o(
          C,
          t,
          n,
          y,
          !!C.dynamicChildren
        );
      }
    }
  },
  move: ti,
  hydrate: cf
};
function ti(e, t, n, { o: { insert: o }, m: i }, r = 2) {
  r === 0 && o(e.targetAnchor, t, n);
  const { el: s, anchor: l, shapeFlag: a, children: u, props: c } = e, d = r === 2;
  if (d && o(s, t, n), (!d || wo(c)) && a & 16)
    for (let v = 0; v < u.length; v++)
      i(
        u[v],
        t,
        n,
        2
      );
  d && o(l, t, n);
}
function cf(e, t, n, o, i, r, {
  o: { nextSibling: s, parentNode: l, querySelector: a, insert: u, createText: c }
}, d) {
  function v(C, I, $, V) {
    I.anchor = d(
      s(C),
      I,
      l(C),
      n,
      o,
      i,
      r
    ), I.targetStart = $, I.targetAnchor = V;
  }
  const y = t.target = Br(
    t.props,
    a
  ), k = wo(t.props);
  if (y) {
    const C = y._lpa || y.firstChild;
    if (t.shapeFlag & 16)
      if (k)
        v(
          e,
          t,
          C,
          C && s(C)
        );
      else {
        t.anchor = s(e);
        let I = C;
        for (; I; ) {
          if (I && I.nodeType === 8) {
            if (I.data === "teleport start anchor")
              t.targetStart = I;
            else if (I.data === "teleport anchor") {
              t.targetAnchor = I, y._lpa = t.targetAnchor && s(t.targetAnchor);
              break;
            }
          }
          I = s(I);
        }
        t.targetAnchor || ru(y, t, c, u), d(
          C && s(C),
          t,
          y,
          n,
          o,
          i,
          r
        );
      }
    pi(t, k);
  } else k && t.shapeFlag & 16 && v(e, t, e, s(e));
  return t.anchor && s(t.anchor);
}
const df = iu;
function pi(e, t) {
  const n = e.ctx;
  if (n && n.ut) {
    let o, i;
    for (t ? (o = e.el, i = e.anchor) : (o = e.targetStart, i = e.targetAnchor); o && o !== i; )
      o.nodeType === 1 && o.setAttribute("data-v-owner", n.uid), o = o.nextSibling;
    n.ut();
  }
}
function ru(e, t, n, o) {
  const i = t.targetStart = n(""), r = t.targetAnchor = n("");
  return i[ou] = r, e && (o(i, e), o(r, e)), r;
}
const ff = /* @__PURE__ */ Symbol("_leaveCb");
function _s(e, t) {
  e.shapeFlag & 6 && e.component ? (e.transition = t, _s(e.component.subTree, t)) : e.shapeFlag & 128 ? (e.ssContent.transition = t.clone(e.ssContent), e.ssFallback.transition = t.clone(e.ssFallback)) : e.transition = t;
}
// @__NO_SIDE_EFFECTS__
function He(e, t) {
  return Ee(e) ? (
    // #8236: extend call and options.name access are considered side-effects
    // by Rollup, so we have to wrap it in a pure-annotated IIFE.
    lt({ name: e.name }, t, { setup: e })
  ) : e;
}
function su(e) {
  e.ids = [e.ids[0] + e.ids[2]++ + "-", 0, 0];
}
const Mi = /* @__PURE__ */ new WeakMap();
function bo(e, t, n, o, i = !1) {
  if (_e(e)) {
    e.forEach(
      (k, C) => bo(
        k,
        t && (_e(t) ? t[C] : t),
        n,
        o,
        i
      )
    );
    return;
  }
  if (Wn(o) && !i) {
    o.shapeFlag & 512 && o.type.__asyncResolved && o.component.subTree.component && bo(e, t, n, o.component.subTree);
    return;
  }
  const r = o.shapeFlag & 4 ? nr(o.component) : o.el, s = i ? null : r, { i: l, r: a } = e, u = t && t.r, c = l.refs === ze ? l.refs = {} : l.refs, d = l.setupState, v = Pe(d), y = d === ze ? Ca : (k) => De(v, k);
  if (u != null && u !== a) {
    if (nl(t), Ye(u))
      c[u] = null, y(u) && (d[u] = null);
    else if (Xe(u)) {
      u.value = null;
      const k = t;
      k.k && (c[k.k] = null);
    }
  }
  if (Ee(a))
    Go(a, l, 12, [s, c]);
  else {
    const k = Ye(a), C = Xe(a);
    if (k || C) {
      const I = () => {
        if (e.f) {
          const $ = k ? y(a) ? d[a] : c[a] : a.value;
          if (i)
            _e($) && as($, r);
          else if (_e($))
            $.includes(r) || $.push(r);
          else if (k)
            c[a] = [r], y(a) && (d[a] = c[a]);
          else {
            const V = [r];
            a.value = V, e.k && (c[e.k] = V);
          }
        } else k ? (c[a] = s, y(a) && (d[a] = s)) : C && (a.value = s, e.k && (c[e.k] = s));
      };
      if (s) {
        const $ = () => {
          I(), Mi.delete(e);
        };
        $.id = -1, Mi.set(e, $), ft($, n);
      } else
        nl(e), I();
    }
  }
}
function nl(e) {
  const t = Mi.get(e);
  t && (t.flags |= 8, Mi.delete(e));
}
Xi().requestIdleCallback;
Xi().cancelIdleCallback;
const Wn = (e) => !!e.type.__asyncLoader, lu = (e) => e.type.__isKeepAlive;
function hf(e, t) {
  au(e, "a", t);
}
function pf(e, t) {
  au(e, "da", t);
}
function au(e, t, n = st) {
  const o = e.__wdc || (e.__wdc = () => {
    let i = n;
    for (; i; ) {
      if (i.isDeactivated)
        return;
      i = i.parent;
    }
    return e();
  });
  if (Ji(t, o, n), n) {
    let i = n.parent;
    for (; i && i.parent; )
      lu(i.parent.vnode) && gf(o, t, n, i), i = i.parent;
  }
}
function gf(e, t, n, o) {
  const i = Ji(
    t,
    e,
    o,
    !0
    /* prepend */
  );
  ws(() => {
    as(o[t], i);
  }, n);
}
function Ji(e, t, n = st, o = !1) {
  if (n) {
    const i = n[e] || (n[e] = []), r = t.__weh || (t.__weh = (...s) => {
      nn();
      const l = Yo(n), a = Lt(t, n, e, s);
      return l(), on(), a;
    });
    return o ? i.unshift(r) : i.push(r), r;
  }
}
const ln = (e) => (t, n = st) => {
  (!$o || e === "sp") && Ji(e, (...o) => t(...o), n);
}, uu = ln("bm"), Ft = ln("m"), vf = ln(
  "bu"
), mf = ln("u"), Qi = ln(
  "bum"
), ws = ln("um"), yf = ln(
  "sp"
), _f = ln("rtg"), wf = ln("rtc");
function bf(e, t = st) {
  Ji("ec", e, t);
}
const cu = "components";
function du(e, t) {
  return hu(cu, e, !0, t) || e;
}
const fu = /* @__PURE__ */ Symbol.for("v-ndc");
function Ln(e) {
  return Ye(e) ? hu(cu, e, !1) || e : e || fu;
}
function hu(e, t, n = !0, o = !1) {
  const i = nt || st;
  if (i) {
    const r = i.type;
    {
      const l = ah(
        r,
        !1
      );
      if (l && (l === t || l === St(t) || l === Yi(St(t))))
        return r;
    }
    const s = (
      // local registration
      // check instance[type] first which is resolved for options API
      ol(i[e] || r[e], t) || // global registration
      ol(i.appContext[e], t)
    );
    return !s && o ? r : s;
  }
}
function ol(e, t) {
  return e && (e[t] || e[St(t)] || e[Yi(St(t))]);
}
function Ve(e, t, n, o) {
  let i;
  const r = n && n[o], s = _e(e);
  if (s || Ye(e)) {
    const l = s && Gn(e);
    let a = !1, u = !1;
    l && (a = !bt(e), u = gn(e), e = ji(e)), i = new Array(e.length);
    for (let c = 0, d = e.length; c < d; c++)
      i[c] = t(
        a ? u ? Ci(tt(e[c])) : tt(e[c]) : e[c],
        c,
        void 0,
        r && r[c]
      );
  } else if (typeof e == "number") {
    i = new Array(e);
    for (let l = 0; l < e; l++)
      i[l] = t(l + 1, l, void 0, r && r[l]);
  } else if (Be(e))
    if (e[Symbol.iterator])
      i = Array.from(
        e,
        (l, a) => t(l, a, void 0, r && r[a])
      );
    else {
      const l = Object.keys(e);
      i = new Array(l.length);
      for (let a = 0, u = l.length; a < u; a++) {
        const c = l[a];
        i[a] = t(e[c], c, a, r && r[a]);
      }
    }
  else
    i = [];
  return n && (n[o] = i), i;
}
function Ue(e, t, n = {}, o, i) {
  if (nt.ce || nt.parent && Wn(nt.parent) && nt.parent.ce) {
    const u = Object.keys(n).length > 0;
    return t !== "default" && (n.name = t), A(), We(
      pe,
      null,
      [Ie("slot", n, o && o())],
      u ? -2 : 64
    );
  }
  let r = e[t];
  r && r._c && (r._d = !1), A();
  const s = r && pu(r(n)), l = n.key || // slot content array of a dynamic conditional slot may have a branch
  // key attached in the `createSlots` helper, respect that
  s && s.key, a = We(
    pe,
    {
      key: (l && !kt(l) ? l : `_${t}`) + // #7256 force differentiate fallback content from actual content
      (!s && o ? "_fb" : "")
    },
    s || (o ? o() : []),
    s && e._ === 1 ? 64 : -2
  );
  return a.scopeId && (a.slotScopeIds = [a.scopeId + "-s"]), r && r._c && (r._d = !0), a;
}
function pu(e) {
  return e.some((t) => Io(t) ? !(t.type === rn || t.type === pe && !pu(t.children)) : !0) ? e : null;
}
const zr = (e) => e ? Du(e) ? nr(e) : zr(e.parent) : null, xo = (
  // Move PURE marker to new line to workaround compiler discarding it
  // due to type annotation
  /* @__PURE__ */ lt(/* @__PURE__ */ Object.create(null), {
    $: (e) => e,
    $el: (e) => e.vnode.el,
    $data: (e) => e.data,
    $props: (e) => e.props,
    $attrs: (e) => e.attrs,
    $slots: (e) => e.slots,
    $refs: (e) => e.refs,
    $parent: (e) => zr(e.parent),
    $root: (e) => zr(e.root),
    $host: (e) => e.ce,
    $emit: (e) => e.emit,
    $options: (e) => mu(e),
    $forceUpdate: (e) => e.f || (e.f = () => {
      ys(e.update);
    }),
    $nextTick: (e) => e.n || (e.n = xt.bind(e.proxy)),
    $watch: (e) => Yf.bind(e)
  })
), wr = (e, t) => e !== ze && !e.__isScriptSetup && De(e, t), xf = {
  get({ _: e }, t) {
    if (t === "__v_skip")
      return !0;
    const { ctx: n, setupState: o, data: i, props: r, accessCache: s, type: l, appContext: a } = e;
    let u;
    if (t[0] !== "$") {
      const y = s[t];
      if (y !== void 0)
        switch (y) {
          case 1:
            return o[t];
          case 2:
            return i[t];
          case 4:
            return n[t];
          case 3:
            return r[t];
        }
      else {
        if (wr(o, t))
          return s[t] = 1, o[t];
        if (i !== ze && De(i, t))
          return s[t] = 2, i[t];
        if (
          // only cache other properties when instance has declared (thus stable)
          // props
          (u = e.propsOptions[0]) && De(u, t)
        )
          return s[t] = 3, r[t];
        if (n !== ze && De(n, t))
          return s[t] = 4, n[t];
        Hr && (s[t] = 0);
      }
    }
    const c = xo[t];
    let d, v;
    if (c)
      return t === "$attrs" && rt(e.attrs, "get", ""), c(e);
    if (
      // css module (injected by vue-loader)
      (d = l.__cssModules) && (d = d[t])
    )
      return d;
    if (n !== ze && De(n, t))
      return s[t] = 4, n[t];
    if (
      // global properties
      v = a.config.globalProperties, De(v, t)
    )
      return v[t];
  },
  set({ _: e }, t, n) {
    const { data: o, setupState: i, ctx: r } = e;
    return wr(i, t) ? (i[t] = n, !0) : o !== ze && De(o, t) ? (o[t] = n, !0) : De(e.props, t) || t[0] === "$" && t.slice(1) in e ? !1 : (r[t] = n, !0);
  },
  has({
    _: { data: e, setupState: t, accessCache: n, ctx: o, appContext: i, propsOptions: r, type: s }
  }, l) {
    let a, u;
    return !!(n[l] || e !== ze && l[0] !== "$" && De(e, l) || wr(t, l) || (a = r[0]) && De(a, l) || De(o, l) || De(xo, l) || De(i.config.globalProperties, l) || (u = s.__cssModules) && u[l]);
  },
  defineProperty(e, t, n) {
    return n.get != null ? e._.accessCache[t] = 0 : De(n, "value") && this.set(e, t, n.value, null), Reflect.defineProperty(e, t, n);
  }
};
function Sf() {
  return gu().slots;
}
function Ef() {
  return gu().attrs;
}
function gu(e) {
  const t = yn();
  return t.setupContext || (t.setupContext = Ru(t));
}
function il(e) {
  return _e(e) ? e.reduce(
    (t, n) => (t[n] = null, t),
    {}
  ) : e;
}
function Cf(e, t) {
  const n = {};
  for (const o in e)
    t.includes(o) || Object.defineProperty(n, o, {
      enumerable: !0,
      get: () => e[o]
    });
  return n;
}
let Hr = !0;
function Nf(e) {
  const t = mu(e), n = e.proxy, o = e.ctx;
  Hr = !1, t.beforeCreate && rl(t.beforeCreate, e, "bc");
  const {
    // state
    data: i,
    computed: r,
    methods: s,
    watch: l,
    provide: a,
    inject: u,
    // lifecycle
    created: c,
    beforeMount: d,
    mounted: v,
    beforeUpdate: y,
    updated: k,
    activated: C,
    deactivated: I,
    beforeDestroy: $,
    beforeUnmount: V,
    destroyed: S,
    unmounted: N,
    render: Y,
    renderTracked: Z,
    renderTriggered: q,
    errorCaptured: X,
    serverPrefetch: oe,
    // public API
    expose: J,
    inheritAttrs: W,
    // assets
    components: P,
    directives: ce,
    filters: T
  } = t;
  if (u && kf(u, o, null), s)
    for (const L in s) {
      const F = s[L];
      Ee(F) && (o[L] = F.bind(n));
    }
  if (i) {
    const L = i.call(n, n);
    Be(L) && (e.data = Zi(L));
  }
  if (Hr = !0, r)
    for (const L in r) {
      const F = r[L], Q = Ee(F) ? F.bind(n, n) : Ee(F.get) ? F.get.bind(n, n) : Bt, ee = !Ee(F) && Ee(F.set) ? F.set.bind(n) : Bt, ie = ve({
        get: Q,
        set: ee
      });
      Object.defineProperty(o, L, {
        enumerable: !0,
        configurable: !0,
        get: () => ie.value,
        set: (le) => ie.value = le
      });
    }
  if (l)
    for (const L in l)
      vu(l[L], o, n, L);
  if (a) {
    const L = Ee(a) ? a.call(n) : a;
    Reflect.ownKeys(L).forEach((F) => {
      $n(F, L[F]);
    });
  }
  c && rl(c, e, "c");
  function D(L, F) {
    _e(F) ? F.forEach((Q) => L(Q.bind(n))) : F && L(F.bind(n));
  }
  if (D(uu, d), D(Ft, v), D(vf, y), D(mf, k), D(hf, C), D(pf, I), D(bf, X), D(wf, Z), D(_f, q), D(Qi, V), D(ws, N), D(yf, oe), _e(J))
    if (J.length) {
      const L = e.exposed || (e.exposed = {});
      J.forEach((F) => {
        Object.defineProperty(L, F, {
          get: () => n[F],
          set: (Q) => n[F] = Q,
          enumerable: !0
        });
      });
    } else e.exposed || (e.exposed = {});
  Y && e.render === Bt && (e.render = Y), W != null && (e.inheritAttrs = W), P && (e.components = P), ce && (e.directives = ce), oe && su(e);
}
function kf(e, t, n = Bt) {
  _e(e) && (e = Lr(e));
  for (const o in e) {
    const i = e[o];
    let r;
    Be(i) ? "default" in i ? r = zt(
      i.from || o,
      i.default,
      !0
    ) : r = zt(i.from || o) : r = zt(i), Xe(r) ? Object.defineProperty(t, o, {
      enumerable: !0,
      configurable: !0,
      get: () => r.value,
      set: (s) => r.value = s
    }) : t[o] = r;
  }
}
function rl(e, t, n) {
  Lt(
    _e(e) ? e.map((o) => o.bind(t.proxy)) : e.bind(t.proxy),
    t,
    n
  );
}
function vu(e, t, n, o) {
  let i = o.includes(".") ? Mu(n, o) : () => n[o];
  if (Ye(e)) {
    const r = t[e];
    Ee(r) && Me(i, r);
  } else if (Ee(e))
    Me(i, e.bind(n));
  else if (Be(e))
    if (_e(e))
      e.forEach((r) => vu(r, t, n, o));
    else {
      const r = Ee(e.handler) ? e.handler.bind(n) : t[e.handler];
      Ee(r) && Me(i, r, e);
    }
}
function mu(e) {
  const t = e.type, { mixins: n, extends: o } = t, {
    mixins: i,
    optionsCache: r,
    config: { optionMergeStrategies: s }
  } = e.appContext, l = r.get(t);
  let a;
  return l ? a = l : !i.length && !n && !o ? a = t : (a = {}, i.length && i.forEach(
    (u) => Ii(a, u, s, !0)
  ), Ii(a, t, s)), Be(t) && r.set(t, a), a;
}
function Ii(e, t, n, o = !1) {
  const { mixins: i, extends: r } = t;
  r && Ii(e, r, n, !0), i && i.forEach(
    (s) => Ii(e, s, n, !0)
  );
  for (const s in t)
    if (!(o && s === "expose")) {
      const l = Tf[s] || n && n[s];
      e[s] = l ? l(e[s], t[s]) : t[s];
    }
  return e;
}
const Tf = {
  data: sl,
  props: ll,
  emits: ll,
  // objects
  methods: fo,
  computed: fo,
  // lifecycle
  beforeCreate: dt,
  created: dt,
  beforeMount: dt,
  mounted: dt,
  beforeUpdate: dt,
  updated: dt,
  beforeDestroy: dt,
  beforeUnmount: dt,
  destroyed: dt,
  unmounted: dt,
  activated: dt,
  deactivated: dt,
  errorCaptured: dt,
  serverPrefetch: dt,
  // assets
  components: fo,
  directives: fo,
  // watch
  watch: If,
  // provide / inject
  provide: sl,
  inject: Mf
};
function sl(e, t) {
  return t ? e ? function() {
    return lt(
      Ee(e) ? e.call(this, this) : e,
      Ee(t) ? t.call(this, this) : t
    );
  } : t : e;
}
function Mf(e, t) {
  return fo(Lr(e), Lr(t));
}
function Lr(e) {
  if (_e(e)) {
    const t = {};
    for (let n = 0; n < e.length; n++)
      t[e[n]] = e[n];
    return t;
  }
  return e;
}
function dt(e, t) {
  return e ? [...new Set([].concat(e, t))] : t;
}
function fo(e, t) {
  return e ? lt(/* @__PURE__ */ Object.create(null), e, t) : t;
}
function ll(e, t) {
  return e ? _e(e) && _e(t) ? [.../* @__PURE__ */ new Set([...e, ...t])] : lt(
    /* @__PURE__ */ Object.create(null),
    il(e),
    il(t ?? {})
  ) : t;
}
function If(e, t) {
  if (!e) return t;
  if (!t) return e;
  const n = lt(/* @__PURE__ */ Object.create(null), e);
  for (const o in t)
    n[o] = dt(e[o], t[o]);
  return n;
}
function yu() {
  return {
    app: null,
    config: {
      isNativeTag: Ca,
      performance: !1,
      globalProperties: {},
      optionMergeStrategies: {},
      errorHandler: void 0,
      warnHandler: void 0,
      compilerOptions: {}
    },
    mixins: [],
    components: {},
    directives: {},
    provides: /* @__PURE__ */ Object.create(null),
    optionsCache: /* @__PURE__ */ new WeakMap(),
    propsCache: /* @__PURE__ */ new WeakMap(),
    emitsCache: /* @__PURE__ */ new WeakMap()
  };
}
let $f = 0;
function Pf(e, t) {
  return function(o, i = null) {
    Ee(o) || (o = lt({}, o)), i != null && !Be(i) && (i = null);
    const r = yu(), s = /* @__PURE__ */ new WeakSet(), l = [];
    let a = !1;
    const u = r.app = {
      _uid: $f++,
      _component: o,
      _props: i,
      _container: null,
      _context: r,
      _instance: null,
      version: dh,
      get config() {
        return r.config;
      },
      set config(c) {
      },
      use(c, ...d) {
        return s.has(c) || (c && Ee(c.install) ? (s.add(c), c.install(u, ...d)) : Ee(c) && (s.add(c), c(u, ...d))), u;
      },
      mixin(c) {
        return r.mixins.includes(c) || r.mixins.push(c), u;
      },
      component(c, d) {
        return d ? (r.components[c] = d, u) : r.components[c];
      },
      directive(c, d) {
        return d ? (r.directives[c] = d, u) : r.directives[c];
      },
      mount(c, d, v) {
        if (!a) {
          const y = u._ceVNode || Ie(o, i);
          return y.appContext = r, v === !0 ? v = "svg" : v === !1 && (v = void 0), e(y, c, v), a = !0, u._container = c, c.__vue_app__ = u, nr(y.component);
        }
      },
      onUnmount(c) {
        l.push(c);
      },
      unmount() {
        a && (Lt(
          l,
          u._instance,
          16
        ), e(null, u._container), delete u._container.__vue_app__);
      },
      provide(c, d) {
        return r.provides[c] = d, u;
      },
      runWithContext(c) {
        const d = Xn;
        Xn = u;
        try {
          return c();
        } finally {
          Xn = d;
        }
      }
    };
    return u;
  };
}
let Xn = null;
function $n(e, t) {
  if (st) {
    let n = st.provides;
    const o = st.parent && st.parent.provides;
    o === n && (n = st.provides = Object.create(o)), n[e] = t;
  }
}
function zt(e, t, n = !1) {
  const o = yn();
  if (o || Xn) {
    let i = Xn ? Xn._context.provides : o ? o.parent == null || o.ce ? o.vnode.appContext && o.vnode.appContext.provides : o.parent.provides : void 0;
    if (i && e in i)
      return i[e];
    if (arguments.length > 1)
      return n && Ee(t) ? t.call(o && o.proxy) : t;
  }
}
const _u = {}, wu = () => Object.create(_u), bu = (e) => Object.getPrototypeOf(e) === _u;
function Af(e, t, n, o = !1) {
  const i = {}, r = wu();
  e.propsDefaults = /* @__PURE__ */ Object.create(null), xu(e, t, i, r);
  for (const s in e.propsOptions[0])
    s in i || (i[s] = void 0);
  n ? e.props = o ? i : Xd(i) : e.type.props ? e.props = i : e.props = r, e.attrs = r;
}
function Df(e, t, n, o) {
  const {
    props: i,
    attrs: r,
    vnode: { patchFlag: s }
  } = e, l = Pe(i), [a] = e.propsOptions;
  let u = !1;
  if (
    // always force full diff in dev
    // - #1942 if hmr is enabled with sfc component
    // - vite#872 non-sfc component used by sfc component
    (o || s > 0) && !(s & 16)
  ) {
    if (s & 8) {
      const c = e.vnode.dynamicProps;
      for (let d = 0; d < c.length; d++) {
        let v = c[d];
        if (er(e.emitsOptions, v))
          continue;
        const y = t[v];
        if (a)
          if (De(r, v))
            y !== r[v] && (r[v] = y, u = !0);
          else {
            const k = St(v);
            i[k] = Fr(
              a,
              l,
              k,
              y,
              e,
              !1
            );
          }
        else
          y !== r[v] && (r[v] = y, u = !0);
      }
    }
  } else {
    xu(e, t, i, r) && (u = !0);
    let c;
    for (const d in l)
      (!t || // for camelCase
      !De(t, d) && // it's possible the original props was passed in as kebab-case
      // and converted to camelCase (#955)
      ((c = On(d)) === d || !De(t, c))) && (a ? n && // for camelCase
      (n[d] !== void 0 || // for kebab-case
      n[c] !== void 0) && (i[d] = Fr(
        a,
        l,
        d,
        void 0,
        e,
        !0
      )) : delete i[d]);
    if (r !== l)
      for (const d in r)
        (!t || !De(t, d)) && (delete r[d], u = !0);
  }
  u && jt(e.attrs, "set", "");
}
function xu(e, t, n, o) {
  const [i, r] = e.propsOptions;
  let s = !1, l;
  if (t)
    for (let a in t) {
      if (vo(a))
        continue;
      const u = t[a];
      let c;
      i && De(i, c = St(a)) ? !r || !r.includes(c) ? n[c] = u : (l || (l = {}))[c] = u : er(e.emitsOptions, a) || (!(a in o) || u !== o[a]) && (o[a] = u, s = !0);
    }
  if (r) {
    const a = Pe(n), u = l || ze;
    for (let c = 0; c < r.length; c++) {
      const d = r[c];
      n[d] = Fr(
        i,
        a,
        d,
        u[d],
        e,
        !De(u, d)
      );
    }
  }
  return s;
}
function Fr(e, t, n, o, i, r) {
  const s = e[n];
  if (s != null) {
    const l = De(s, "default");
    if (l && o === void 0) {
      const a = s.default;
      if (s.type !== Function && !s.skipFactory && Ee(a)) {
        const { propsDefaults: u } = i;
        if (n in u)
          o = u[n];
        else {
          const c = Yo(i);
          o = u[n] = a.call(
            null,
            t
          ), c();
        }
      } else
        o = a;
      i.ce && i.ce._setProp(n, o);
    }
    s[
      0
      /* shouldCast */
    ] && (r && !l ? o = !1 : s[
      1
      /* shouldCastTrue */
    ] && (o === "" || o === On(n)) && (o = !0));
  }
  return o;
}
const Of = /* @__PURE__ */ new WeakMap();
function Su(e, t, n = !1) {
  const o = n ? Of : t.propsCache, i = o.get(e);
  if (i)
    return i;
  const r = e.props, s = {}, l = [];
  let a = !1;
  if (!Ee(e)) {
    const c = (d) => {
      a = !0;
      const [v, y] = Su(d, t, !0);
      lt(s, v), y && l.push(...y);
    };
    !n && t.mixins.length && t.mixins.forEach(c), e.extends && c(e.extends), e.mixins && e.mixins.forEach(c);
  }
  if (!r && !a)
    return Be(e) && o.set(e, Fn), Fn;
  if (_e(r))
    for (let c = 0; c < r.length; c++) {
      const d = St(r[c]);
      al(d) && (s[d] = ze);
    }
  else if (r)
    for (const c in r) {
      const d = St(c);
      if (al(d)) {
        const v = r[c], y = s[d] = _e(v) || Ee(v) ? { type: v } : lt({}, v), k = y.type;
        let C = !1, I = !0;
        if (_e(k))
          for (let $ = 0; $ < k.length; ++$) {
            const V = k[$], S = Ee(V) && V.name;
            if (S === "Boolean") {
              C = !0;
              break;
            } else S === "String" && (I = !1);
          }
        else
          C = Ee(k) && k.name === "Boolean";
        y[
          0
          /* shouldCast */
        ] = C, y[
          1
          /* shouldCastTrue */
        ] = I, (C || De(y, "default")) && l.push(d);
      }
    }
  const u = [s, l];
  return Be(e) && o.set(e, u), u;
}
function al(e) {
  return e[0] !== "$" && !vo(e);
}
const bs = (e) => e === "_" || e === "_ctx" || e === "$stable", xs = (e) => _e(e) ? e.map(Ot) : [Ot(e)], Rf = (e, t, n) => {
  if (t._n)
    return t;
  const o = _t((...i) => xs(t(...i)), n);
  return o._c = !1, o;
}, Eu = (e, t, n) => {
  const o = e._ctx;
  for (const i in e) {
    if (bs(i)) continue;
    const r = e[i];
    if (Ee(r))
      t[i] = Rf(i, r, o);
    else if (r != null) {
      const s = xs(r);
      t[i] = () => s;
    }
  }
}, Cu = (e, t) => {
  const n = xs(t);
  e.slots.default = () => n;
}, Nu = (e, t, n) => {
  for (const o in t)
    (n || !bs(o)) && (e[o] = t[o]);
}, Vf = (e, t, n) => {
  const o = e.slots = wu();
  if (e.vnode.shapeFlag & 32) {
    const i = t._;
    i ? (Nu(o, t, n), n && Ma(o, "_", i, !0)) : Eu(t, o);
  } else t && Cu(e, t);
}, Bf = (e, t, n) => {
  const { vnode: o, slots: i } = e;
  let r = !0, s = ze;
  if (o.shapeFlag & 32) {
    const l = t._;
    l ? n && l === 1 ? r = !1 : Nu(i, t, n) : (r = !t.$stable, Eu(t, i)), s = t;
  } else t && (Cu(e, t), s = { default: 1 });
  if (r)
    for (const l in i)
      !bs(l) && s[l] == null && delete i[l];
}, ft = Qf;
function zf(e) {
  return Hf(e);
}
function Hf(e, t) {
  const n = Xi();
  n.__VUE__ = !0;
  const {
    insert: o,
    remove: i,
    patchProp: r,
    createElement: s,
    createText: l,
    createComment: a,
    setText: u,
    setElementText: c,
    parentNode: d,
    nextSibling: v,
    setScopeId: y = Bt,
    insertStaticContent: k
  } = e, C = (g, x, h, p = null, f = null, _ = null, b = void 0, B = null, O = !!x.dynamicChildren) => {
    if (g === x)
      return;
    g && !ao(g, x) && (p = de(g), le(g, f, _, !0), g = null), x.patchFlag === -2 && (O = !1, x.dynamicChildren = null);
    const { type: R, ref: U, shapeFlag: H } = x;
    switch (R) {
      case tr:
        I(g, x, h, p);
        break;
      case rn:
        $(g, x, h, p);
        break;
      case gi:
        g == null && V(x, h, p, b);
        break;
      case pe:
        P(
          g,
          x,
          h,
          p,
          f,
          _,
          b,
          B,
          O
        );
        break;
      default:
        H & 1 ? Y(
          g,
          x,
          h,
          p,
          f,
          _,
          b,
          B,
          O
        ) : H & 6 ? ce(
          g,
          x,
          h,
          p,
          f,
          _,
          b,
          B,
          O
        ) : (H & 64 || H & 128) && R.process(
          g,
          x,
          h,
          p,
          f,
          _,
          b,
          B,
          O,
          me
        );
    }
    U != null && f ? bo(U, g && g.ref, _, x || g, !x) : U == null && g && g.ref != null && bo(g.ref, null, _, g, !0);
  }, I = (g, x, h, p) => {
    if (g == null)
      o(
        x.el = l(x.children),
        h,
        p
      );
    else {
      const f = x.el = g.el;
      x.children !== g.children && u(f, x.children);
    }
  }, $ = (g, x, h, p) => {
    g == null ? o(
      x.el = a(x.children || ""),
      h,
      p
    ) : x.el = g.el;
  }, V = (g, x, h, p) => {
    [g.el, g.anchor] = k(
      g.children,
      x,
      h,
      p,
      g.el,
      g.anchor
    );
  }, S = ({ el: g, anchor: x }, h, p) => {
    let f;
    for (; g && g !== x; )
      f = v(g), o(g, h, p), g = f;
    o(x, h, p);
  }, N = ({ el: g, anchor: x }) => {
    let h;
    for (; g && g !== x; )
      h = v(g), i(g), g = h;
    i(x);
  }, Y = (g, x, h, p, f, _, b, B, O) => {
    if (x.type === "svg" ? b = "svg" : x.type === "math" && (b = "mathml"), g == null)
      Z(
        x,
        h,
        p,
        f,
        _,
        b,
        B,
        O
      );
    else {
      const R = g.el && g.el._isVueCE ? g.el : null;
      try {
        R && R._beginPatch(), oe(
          g,
          x,
          f,
          _,
          b,
          B,
          O
        );
      } finally {
        R && R._endPatch();
      }
    }
  }, Z = (g, x, h, p, f, _, b, B) => {
    let O, R;
    const { props: U, shapeFlag: H, transition: j, dirs: ne } = g;
    if (O = g.el = s(
      g.type,
      _,
      U && U.is,
      U
    ), H & 8 ? c(O, g.children) : H & 16 && X(
      g.children,
      O,
      null,
      p,
      f,
      br(g, _),
      b,
      B
    ), ne && bn(g, null, p, "created"), q(O, g, g.scopeId, b, p), U) {
      for (const Ce in U)
        Ce !== "value" && !vo(Ce) && r(O, Ce, null, U[Ce], _, p);
      "value" in U && r(O, "value", null, U.value, _), (R = U.onVnodeBeforeMount) && $t(R, p, g);
    }
    ne && bn(g, null, p, "beforeMount");
    const xe = Lf(f, j);
    xe && j.beforeEnter(O), o(O, x, h), ((R = U && U.onVnodeMounted) || xe || ne) && ft(() => {
      R && $t(R, p, g), xe && j.enter(O), ne && bn(g, null, p, "mounted");
    }, f);
  }, q = (g, x, h, p, f) => {
    if (h && y(g, h), p)
      for (let _ = 0; _ < p.length; _++)
        y(g, p[_]);
    if (f) {
      let _ = f.subTree;
      if (x === _ || $u(_.type) && (_.ssContent === x || _.ssFallback === x)) {
        const b = f.vnode;
        q(
          g,
          b,
          b.scopeId,
          b.slotScopeIds,
          f.parent
        );
      }
    }
  }, X = (g, x, h, p, f, _, b, B, O = 0) => {
    for (let R = O; R < g.length; R++) {
      const U = g[R] = B ? dn(g[R]) : Ot(g[R]);
      C(
        null,
        U,
        x,
        h,
        p,
        f,
        _,
        b,
        B
      );
    }
  }, oe = (g, x, h, p, f, _, b) => {
    const B = x.el = g.el;
    let { patchFlag: O, dynamicChildren: R, dirs: U } = x;
    O |= g.patchFlag & 16;
    const H = g.props || ze, j = x.props || ze;
    let ne;
    if (h && xn(h, !1), (ne = j.onVnodeBeforeUpdate) && $t(ne, h, x, g), U && bn(x, g, h, "beforeUpdate"), h && xn(h, !0), (H.innerHTML && j.innerHTML == null || H.textContent && j.textContent == null) && c(B, ""), R ? J(
      g.dynamicChildren,
      R,
      B,
      h,
      p,
      br(x, f),
      _
    ) : b || F(
      g,
      x,
      B,
      null,
      h,
      p,
      br(x, f),
      _,
      !1
    ), O > 0) {
      if (O & 16)
        W(B, H, j, h, f);
      else if (O & 2 && H.class !== j.class && r(B, "class", null, j.class, f), O & 4 && r(B, "style", H.style, j.style, f), O & 8) {
        const xe = x.dynamicProps;
        for (let Ce = 0; Ce < xe.length; Ce++) {
          const Ne = xe[Ce], et = H[Ne], Ze = j[Ne];
          (Ze !== et || Ne === "value") && r(B, Ne, et, Ze, f, h);
        }
      }
      O & 1 && g.children !== x.children && c(B, x.children);
    } else !b && R == null && W(B, H, j, h, f);
    ((ne = j.onVnodeUpdated) || U) && ft(() => {
      ne && $t(ne, h, x, g), U && bn(x, g, h, "updated");
    }, p);
  }, J = (g, x, h, p, f, _, b) => {
    for (let B = 0; B < x.length; B++) {
      const O = g[B], R = x[B], U = (
        // oldVNode may be an errored async setup() component inside Suspense
        // which will not have a mounted element
        O.el && // - In the case of a Fragment, we need to provide the actual parent
        // of the Fragment itself so it can move its children.
        (O.type === pe || // - In the case of different nodes, there is going to be a replacement
        // which also requires the correct parent container
        !ao(O, R) || // - In the case of a component, it could contain anything.
        O.shapeFlag & 198) ? d(O.el) : (
          // In other cases, the parent container is not actually used so we
          // just pass the block element here to avoid a DOM parentNode call.
          h
        )
      );
      C(
        O,
        R,
        U,
        null,
        p,
        f,
        _,
        b,
        !0
      );
    }
  }, W = (g, x, h, p, f) => {
    if (x !== h) {
      if (x !== ze)
        for (const _ in x)
          !vo(_) && !(_ in h) && r(
            g,
            _,
            x[_],
            null,
            f,
            p
          );
      for (const _ in h) {
        if (vo(_)) continue;
        const b = h[_], B = x[_];
        b !== B && _ !== "value" && r(g, _, B, b, f, p);
      }
      "value" in h && r(g, "value", x.value, h.value, f);
    }
  }, P = (g, x, h, p, f, _, b, B, O) => {
    const R = x.el = g ? g.el : l(""), U = x.anchor = g ? g.anchor : l("");
    let { patchFlag: H, dynamicChildren: j, slotScopeIds: ne } = x;
    ne && (B = B ? B.concat(ne) : ne), g == null ? (o(R, h, p), o(U, h, p), X(
      // #10007
      // such fragment like `<></>` will be compiled into
      // a fragment which doesn't have a children.
      // In this case fallback to an empty array
      x.children || [],
      h,
      U,
      f,
      _,
      b,
      B,
      O
    )) : H > 0 && H & 64 && j && // #2715 the previous fragment could've been a BAILed one as a result
    // of renderSlot() with no valid children
    g.dynamicChildren ? (J(
      g.dynamicChildren,
      j,
      h,
      f,
      _,
      b,
      B
    ), // #2080 if the stable fragment has a key, it's a <template v-for> that may
    //  get moved around. Make sure all root level vnodes inherit el.
    // #2134 or if it's a component root, it may also get moved around
    // as the component is being moved.
    (x.key != null || f && x === f.subTree) && Ss(
      g,
      x,
      !0
      /* shallow */
    )) : F(
      g,
      x,
      h,
      U,
      f,
      _,
      b,
      B,
      O
    );
  }, ce = (g, x, h, p, f, _, b, B, O) => {
    x.slotScopeIds = B, g == null ? x.shapeFlag & 512 ? f.ctx.activate(
      x,
      h,
      p,
      b,
      O
    ) : T(
      x,
      h,
      p,
      f,
      _,
      b,
      O
    ) : G(g, x, O);
  }, T = (g, x, h, p, f, _, b) => {
    const B = g.component = ih(
      g,
      p,
      f
    );
    if (lu(g) && (B.ctx.renderer = me), rh(B, !1, b), B.asyncDep) {
      if (f && f.registerDep(B, D, b), !g.el) {
        const O = B.subTree = Ie(rn);
        $(null, O, x, h), g.placeholder = O.el;
      }
    } else
      D(
        B,
        g,
        x,
        h,
        f,
        _,
        b
      );
  }, G = (g, x, h) => {
    const p = x.component = g.component;
    if (qf(g, x, h))
      if (p.asyncDep && !p.asyncResolved) {
        L(p, x, h);
        return;
      } else
        p.next = x, p.update();
    else
      x.el = g.el, p.vnode = x;
  }, D = (g, x, h, p, f, _, b) => {
    const B = () => {
      if (g.isMounted) {
        let { next: H, bu: j, u: ne, parent: xe, vnode: Ce } = g;
        {
          const gt = ku(g);
          if (gt) {
            H && (H.el = Ce.el, L(g, H, b)), gt.asyncDep.then(() => {
              g.isUnmounted || B();
            });
            return;
          }
        }
        let Ne = H, et;
        xn(g, !1), H ? (H.el = Ce.el, L(g, H, b)) : H = Ce, j && fi(j), (et = H.props && H.props.onVnodeBeforeUpdate) && $t(et, xe, H, Ce), xn(g, !0);
        const Ze = cl(g), yt = g.subTree;
        g.subTree = Ze, C(
          yt,
          Ze,
          // parent may have changed if it's in a teleport
          d(yt.el),
          // anchor may have changed if it's in a fragment
          de(yt),
          g,
          f,
          _
        ), H.el = Ze.el, Ne === null && Jf(g, Ze.el), ne && ft(ne, f), (et = H.props && H.props.onVnodeUpdated) && ft(
          () => $t(et, xe, H, Ce),
          f
        );
      } else {
        let H;
        const { el: j, props: ne } = x, { bm: xe, m: Ce, parent: Ne, root: et, type: Ze } = g, yt = Wn(x);
        xn(g, !1), xe && fi(xe), !yt && (H = ne && ne.onVnodeBeforeMount) && $t(H, Ne, x), xn(g, !0);
        {
          et.ce && // @ts-expect-error _def is private
          et.ce._def.shadowRoot !== !1 && et.ce._injectChildStyle(Ze);
          const gt = g.subTree = cl(g);
          C(
            null,
            gt,
            h,
            p,
            g,
            f,
            _
          ), x.el = gt.el;
        }
        if (Ce && ft(Ce, f), !yt && (H = ne && ne.onVnodeMounted)) {
          const gt = x;
          ft(
            () => $t(H, Ne, gt),
            f
          );
        }
        (x.shapeFlag & 256 || Ne && Wn(Ne.vnode) && Ne.vnode.shapeFlag & 256) && g.a && ft(g.a, f), g.isMounted = !0, x = h = p = null;
      }
    };
    g.scope.on();
    const O = g.effect = new Oa(B);
    g.scope.off();
    const R = g.update = O.run.bind(O), U = g.job = O.runIfDirty.bind(O);
    U.i = g, U.id = g.uid, O.scheduler = () => ys(U), xn(g, !0), R();
  }, L = (g, x, h) => {
    x.component = g;
    const p = g.vnode.props;
    g.vnode = x, g.next = null, Df(g, x.props, p, h), Bf(g, x.children, h), nn(), Js(g), on();
  }, F = (g, x, h, p, f, _, b, B, O = !1) => {
    const R = g && g.children, U = g ? g.shapeFlag : 0, H = x.children, { patchFlag: j, shapeFlag: ne } = x;
    if (j > 0) {
      if (j & 128) {
        ee(
          R,
          H,
          h,
          p,
          f,
          _,
          b,
          B,
          O
        );
        return;
      } else if (j & 256) {
        Q(
          R,
          H,
          h,
          p,
          f,
          _,
          b,
          B,
          O
        );
        return;
      }
    }
    ne & 8 ? (U & 16 && re(R, f, _), H !== R && c(h, H)) : U & 16 ? ne & 16 ? ee(
      R,
      H,
      h,
      p,
      f,
      _,
      b,
      B,
      O
    ) : re(R, f, _, !0) : (U & 8 && c(h, ""), ne & 16 && X(
      H,
      h,
      p,
      f,
      _,
      b,
      B,
      O
    ));
  }, Q = (g, x, h, p, f, _, b, B, O) => {
    g = g || Fn, x = x || Fn;
    const R = g.length, U = x.length, H = Math.min(R, U);
    let j;
    for (j = 0; j < H; j++) {
      const ne = x[j] = O ? dn(x[j]) : Ot(x[j]);
      C(
        g[j],
        ne,
        h,
        null,
        f,
        _,
        b,
        B,
        O
      );
    }
    R > U ? re(
      g,
      f,
      _,
      !0,
      !1,
      H
    ) : X(
      x,
      h,
      p,
      f,
      _,
      b,
      B,
      O,
      H
    );
  }, ee = (g, x, h, p, f, _, b, B, O) => {
    let R = 0;
    const U = x.length;
    let H = g.length - 1, j = U - 1;
    for (; R <= H && R <= j; ) {
      const ne = g[R], xe = x[R] = O ? dn(x[R]) : Ot(x[R]);
      if (ao(ne, xe))
        C(
          ne,
          xe,
          h,
          null,
          f,
          _,
          b,
          B,
          O
        );
      else
        break;
      R++;
    }
    for (; R <= H && R <= j; ) {
      const ne = g[H], xe = x[j] = O ? dn(x[j]) : Ot(x[j]);
      if (ao(ne, xe))
        C(
          ne,
          xe,
          h,
          null,
          f,
          _,
          b,
          B,
          O
        );
      else
        break;
      H--, j--;
    }
    if (R > H) {
      if (R <= j) {
        const ne = j + 1, xe = ne < U ? x[ne].el : p;
        for (; R <= j; )
          C(
            null,
            x[R] = O ? dn(x[R]) : Ot(x[R]),
            h,
            xe,
            f,
            _,
            b,
            B,
            O
          ), R++;
      }
    } else if (R > j)
      for (; R <= H; )
        le(g[R], f, _, !0), R++;
    else {
      const ne = R, xe = R, Ce = /* @__PURE__ */ new Map();
      for (R = xe; R <= j; R++) {
        const at = x[R] = O ? dn(x[R]) : Ot(x[R]);
        at.key != null && Ce.set(at.key, R);
      }
      let Ne, et = 0;
      const Ze = j - xe + 1;
      let yt = !1, gt = 0;
      const Mt = new Array(Ze);
      for (R = 0; R < Ze; R++) Mt[R] = 0;
      for (R = ne; R <= H; R++) {
        const at = g[R];
        if (et >= Ze) {
          le(at, f, _, !0);
          continue;
        }
        let vt;
        if (at.key != null)
          vt = Ce.get(at.key);
        else
          for (Ne = xe; Ne <= j; Ne++)
            if (Mt[Ne - xe] === 0 && ao(at, x[Ne])) {
              vt = Ne;
              break;
            }
        vt === void 0 ? le(at, f, _, !0) : (Mt[vt - xe] = R + 1, vt >= gt ? gt = vt : yt = !0, C(
          at,
          x[vt],
          h,
          null,
          f,
          _,
          b,
          B,
          O
        ), et++);
      }
      const Zo = yt ? Ff(Mt) : Fn;
      for (Ne = Zo.length - 1, R = Ze - 1; R >= 0; R--) {
        const at = xe + R, vt = x[at], Ge = x[at + 1], _n = at + 1 < U ? (
          // #13559, fallback to el placeholder for unresolved async component
          Ge.el || Ge.placeholder
        ) : p;
        Mt[R] === 0 ? C(
          null,
          vt,
          h,
          _n,
          f,
          _,
          b,
          B,
          O
        ) : yt && (Ne < 0 || R !== Zo[Ne] ? ie(vt, h, _n, 2) : Ne--);
      }
    }
  }, ie = (g, x, h, p, f = null) => {
    const { el: _, type: b, transition: B, children: O, shapeFlag: R } = g;
    if (R & 6) {
      ie(g.component.subTree, x, h, p);
      return;
    }
    if (R & 128) {
      g.suspense.move(x, h, p);
      return;
    }
    if (R & 64) {
      b.move(g, x, h, me);
      return;
    }
    if (b === pe) {
      o(_, x, h);
      for (let H = 0; H < O.length; H++)
        ie(O[H], x, h, p);
      o(g.anchor, x, h);
      return;
    }
    if (b === gi) {
      S(g, x, h);
      return;
    }
    if (p !== 2 && R & 1 && B)
      if (p === 0)
        B.beforeEnter(_), o(_, x, h), ft(() => B.enter(_), f);
      else {
        const { leave: H, delayLeave: j, afterLeave: ne } = B, xe = () => {
          g.ctx.isUnmounted ? i(_) : o(_, x, h);
        }, Ce = () => {
          _._isLeaving && _[ff](
            !0
            /* cancelled */
          ), H(_, () => {
            xe(), ne && ne();
          });
        };
        j ? j(_, xe, Ce) : Ce();
      }
    else
      o(_, x, h);
  }, le = (g, x, h, p = !1, f = !1) => {
    const {
      type: _,
      props: b,
      ref: B,
      children: O,
      dynamicChildren: R,
      shapeFlag: U,
      patchFlag: H,
      dirs: j,
      cacheIndex: ne
    } = g;
    if (H === -2 && (f = !1), B != null && (nn(), bo(B, null, h, g, !0), on()), ne != null && (x.renderCache[ne] = void 0), U & 256) {
      x.ctx.deactivate(g);
      return;
    }
    const xe = U & 1 && j, Ce = !Wn(g);
    let Ne;
    if (Ce && (Ne = b && b.onVnodeBeforeUnmount) && $t(Ne, x, g), U & 6)
      ae(g.component, h, p);
    else {
      if (U & 128) {
        g.suspense.unmount(h, p);
        return;
      }
      xe && bn(g, null, x, "beforeUnmount"), U & 64 ? g.type.remove(
        g,
        x,
        h,
        me,
        p
      ) : R && // #5154
      // when v-once is used inside a block, setBlockTracking(-1) marks the
      // parent block with hasOnce: true
      // so that it doesn't take the fast path during unmount - otherwise
      // components nested in v-once are never unmounted.
      !R.hasOnce && // #1153: fast path should not be taken for non-stable (v-for) fragments
      (_ !== pe || H > 0 && H & 64) ? re(
        R,
        x,
        h,
        !1,
        !0
      ) : (_ === pe && H & 384 || !f && U & 16) && re(O, x, h), p && we(g);
    }
    (Ce && (Ne = b && b.onVnodeUnmounted) || xe) && ft(() => {
      Ne && $t(Ne, x, g), xe && bn(g, null, x, "unmounted");
    }, h);
  }, we = (g) => {
    const { type: x, el: h, anchor: p, transition: f } = g;
    if (x === pe) {
      Se(h, p);
      return;
    }
    if (x === gi) {
      N(g);
      return;
    }
    const _ = () => {
      i(h), f && !f.persisted && f.afterLeave && f.afterLeave();
    };
    if (g.shapeFlag & 1 && f && !f.persisted) {
      const { leave: b, delayLeave: B } = f, O = () => b(h, _);
      B ? B(g.el, _, O) : O();
    } else
      _();
  }, Se = (g, x) => {
    let h;
    for (; g !== x; )
      h = v(g), i(g), g = h;
    i(x);
  }, ae = (g, x, h) => {
    const { bum: p, scope: f, job: _, subTree: b, um: B, m: O, a: R } = g;
    ul(O), ul(R), p && fi(p), f.stop(), _ && (_.flags |= 8, le(b, g, x, h)), B && ft(B, x), ft(() => {
      g.isUnmounted = !0;
    }, x);
  }, re = (g, x, h, p = !1, f = !1, _ = 0) => {
    for (let b = _; b < g.length; b++)
      le(g[b], x, h, p, f);
  }, de = (g) => {
    if (g.shapeFlag & 6)
      return de(g.component.subTree);
    if (g.shapeFlag & 128)
      return g.suspense.next();
    const x = v(g.anchor || g.el), h = x && x[ou];
    return h ? v(h) : x;
  };
  let ke = !1;
  const $e = (g, x, h) => {
    g == null ? x._vnode && le(x._vnode, null, null, !0) : C(
      x._vnode || null,
      g,
      x,
      null,
      null,
      null,
      h
    ), x._vnode = g, ke || (ke = !0, Js(), eu(), ke = !1);
  }, me = {
    p: C,
    um: le,
    m: ie,
    r: we,
    mt: T,
    mc: X,
    pc: F,
    pbc: J,
    n: de,
    o: e
  };
  return {
    render: $e,
    hydrate: void 0,
    createApp: Pf($e)
  };
}
function br({ type: e, props: t }, n) {
  return n === "svg" && e === "foreignObject" || n === "mathml" && e === "annotation-xml" && t && t.encoding && t.encoding.includes("html") ? void 0 : n;
}
function xn({ effect: e, job: t }, n) {
  n ? (e.flags |= 32, t.flags |= 4) : (e.flags &= -33, t.flags &= -5);
}
function Lf(e, t) {
  return (!e || e && !e.pendingBranch) && t && !t.persisted;
}
function Ss(e, t, n = !1) {
  const o = e.children, i = t.children;
  if (_e(o) && _e(i))
    for (let r = 0; r < o.length; r++) {
      const s = o[r];
      let l = i[r];
      l.shapeFlag & 1 && !l.dynamicChildren && ((l.patchFlag <= 0 || l.patchFlag === 32) && (l = i[r] = dn(i[r]), l.el = s.el), !n && l.patchFlag !== -2 && Ss(s, l)), l.type === tr && // avoid cached text nodes retaining detached dom nodes
      l.patchFlag !== -1 && (l.el = s.el), l.type === rn && !l.el && (l.el = s.el);
    }
}
function Ff(e) {
  const t = e.slice(), n = [0];
  let o, i, r, s, l;
  const a = e.length;
  for (o = 0; o < a; o++) {
    const u = e[o];
    if (u !== 0) {
      if (i = n[n.length - 1], e[i] < u) {
        t[o] = i, n.push(o);
        continue;
      }
      for (r = 0, s = n.length - 1; r < s; )
        l = r + s >> 1, e[n[l]] < u ? r = l + 1 : s = l;
      u < e[n[r]] && (r > 0 && (t[o] = n[r - 1]), n[r] = o);
    }
  }
  for (r = n.length, s = n[r - 1]; r-- > 0; )
    n[r] = s, s = t[s];
  return n;
}
function ku(e) {
  const t = e.subTree.component;
  if (t)
    return t.asyncDep && !t.asyncResolved ? t : ku(t);
}
function ul(e) {
  if (e)
    for (let t = 0; t < e.length; t++)
      e[t].flags |= 8;
}
const Uf = /* @__PURE__ */ Symbol.for("v-scx"), Gf = () => zt(Uf);
function Me(e, t, n) {
  return Tu(e, t, n);
}
function Tu(e, t, n = ze) {
  const { immediate: o, deep: i, flush: r, once: s } = n, l = lt({}, n), a = t && o || !t && r !== "post";
  let u;
  if ($o) {
    if (r === "sync") {
      const y = Gf();
      u = y.__watcherHandles || (y.__watcherHandles = []);
    } else if (!a) {
      const y = () => {
      };
      return y.stop = Bt, y.resume = Bt, y.pause = Bt, y;
    }
  }
  const c = st;
  l.call = (y, k, C) => Lt(y, c, k, C);
  let d = !1;
  r === "post" ? l.scheduler = (y) => {
    ft(y, c && c.suspense);
  } : r !== "sync" && (d = !0, l.scheduler = (y, k) => {
    k ? y() : ys(y);
  }), l.augmentJob = (y) => {
    t && (y.flags |= 4), d && (y.flags |= 2, c && (y.id = c.uid, y.i = c));
  };
  const v = rf(e, t, l);
  return $o && (u ? u.push(v) : a && v()), v;
}
function Yf(e, t, n) {
  const o = this.proxy, i = Ye(e) ? e.includes(".") ? Mu(o, e) : () => o[e] : e.bind(o, o);
  let r;
  Ee(t) ? r = t : (r = t.handler, n = t);
  const s = Yo(this), l = Tu(i, r.bind(o), n);
  return s(), l;
}
function Mu(e, t) {
  const n = t.split(".");
  return () => {
    let o = e;
    for (let i = 0; i < n.length && o; i++)
      o = o[n[i]];
    return o;
  };
}
const Wf = (e, t) => t === "modelValue" || t === "model-value" ? e.modelModifiers : e[`${t}Modifiers`] || e[`${St(t)}Modifiers`] || e[`${On(t)}Modifiers`];
function Xf(e, t, ...n) {
  if (e.isUnmounted) return;
  const o = e.vnode.props || ze;
  let i = n;
  const r = t.startsWith("update:"), s = r && Wf(o, t.slice(7));
  s && (s.trim && (i = n.map((c) => Ye(c) ? c.trim() : c)), s.number && (i = n.map(Wi)));
  let l, a = o[l = gr(t)] || // also try camelCase event handler (#2249)
  o[l = gr(St(t))];
  !a && r && (a = o[l = gr(On(t))]), a && Lt(
    a,
    e,
    6,
    i
  );
  const u = o[l + "Once"];
  if (u) {
    if (!e.emitted)
      e.emitted = {};
    else if (e.emitted[l])
      return;
    e.emitted[l] = !0, Lt(
      u,
      e,
      6,
      i
    );
  }
}
const Kf = /* @__PURE__ */ new WeakMap();
function Iu(e, t, n = !1) {
  const o = n ? Kf : t.emitsCache, i = o.get(e);
  if (i !== void 0)
    return i;
  const r = e.emits;
  let s = {}, l = !1;
  if (!Ee(e)) {
    const a = (u) => {
      const c = Iu(u, t, !0);
      c && (l = !0, lt(s, c));
    };
    !n && t.mixins.length && t.mixins.forEach(a), e.extends && a(e.extends), e.mixins && e.mixins.forEach(a);
  }
  return !r && !l ? (Be(e) && o.set(e, null), null) : (_e(r) ? r.forEach((a) => s[a] = null) : lt(s, r), Be(e) && o.set(e, s), s);
}
function er(e, t) {
  return !e || !Ui(t) ? !1 : (t = t.slice(2).replace(/Once$/, ""), De(e, t[0].toLowerCase() + t.slice(1)) || De(e, On(t)) || De(e, t));
}
function cl(e) {
  const {
    type: t,
    vnode: n,
    proxy: o,
    withProxy: i,
    propsOptions: [r],
    slots: s,
    attrs: l,
    emit: a,
    render: u,
    renderCache: c,
    props: d,
    data: v,
    setupState: y,
    ctx: k,
    inheritAttrs: C
  } = e, I = Ti(e);
  let $, V;
  try {
    if (n.shapeFlag & 4) {
      const N = i || o, Y = N;
      $ = Ot(
        u.call(
          Y,
          N,
          c,
          d,
          y,
          v,
          k
        )
      ), V = l;
    } else {
      const N = t;
      $ = Ot(
        N.length > 1 ? N(
          d,
          { attrs: l, slots: s, emit: a }
        ) : N(
          d,
          null
        )
      ), V = t.props ? l : jf(l);
    }
  } catch (N) {
    So.length = 0, qi(N, e, 1), $ = Ie(rn);
  }
  let S = $;
  if (V && C !== !1) {
    const N = Object.keys(V), { shapeFlag: Y } = S;
    N.length && Y & 7 && (r && N.some(ls) && (V = Zf(
      V,
      r
    )), S = Jn(S, V, !1, !0));
  }
  return n.dirs && (S = Jn(S, null, !1, !0), S.dirs = S.dirs ? S.dirs.concat(n.dirs) : n.dirs), n.transition && _s(S, n.transition), $ = S, Ti(I), $;
}
const jf = (e) => {
  let t;
  for (const n in e)
    (n === "class" || n === "style" || Ui(n)) && ((t || (t = {}))[n] = e[n]);
  return t;
}, Zf = (e, t) => {
  const n = {};
  for (const o in e)
    (!ls(o) || !(o.slice(9) in t)) && (n[o] = e[o]);
  return n;
};
function qf(e, t, n) {
  const { props: o, children: i, component: r } = e, { props: s, children: l, patchFlag: a } = t, u = r.emitsOptions;
  if (t.dirs || t.transition)
    return !0;
  if (n && a >= 0) {
    if (a & 1024)
      return !0;
    if (a & 16)
      return o ? dl(o, s, u) : !!s;
    if (a & 8) {
      const c = t.dynamicProps;
      for (let d = 0; d < c.length; d++) {
        const v = c[d];
        if (s[v] !== o[v] && !er(u, v))
          return !0;
      }
    }
  } else
    return (i || l) && (!l || !l.$stable) ? !0 : o === s ? !1 : o ? s ? dl(o, s, u) : !0 : !!s;
  return !1;
}
function dl(e, t, n) {
  const o = Object.keys(t);
  if (o.length !== Object.keys(e).length)
    return !0;
  for (let i = 0; i < o.length; i++) {
    const r = o[i];
    if (t[r] !== e[r] && !er(n, r))
      return !0;
  }
  return !1;
}
function Jf({ vnode: e, parent: t }, n) {
  for (; t; ) {
    const o = t.subTree;
    if (o.suspense && o.suspense.activeBranch === e && (o.el = e.el), o === e)
      (e = t.vnode).el = n, t = t.parent;
    else
      break;
  }
}
const $u = (e) => e.__isSuspense;
function Qf(e, t) {
  t && t.pendingBranch ? _e(e) ? t.effects.push(...e) : t.effects.push(e) : af(e);
}
const pe = /* @__PURE__ */ Symbol.for("v-fgt"), tr = /* @__PURE__ */ Symbol.for("v-txt"), rn = /* @__PURE__ */ Symbol.for("v-cmt"), gi = /* @__PURE__ */ Symbol.for("v-stc"), So = [];
let pt = null;
function A(e = !1) {
  So.push(pt = e ? null : []);
}
function eh() {
  So.pop(), pt = So[So.length - 1] || null;
}
let qn = 1;
function $i(e, t = !1) {
  qn += e, e < 0 && pt && t && (pt.hasOnce = !0);
}
function Pu(e) {
  return e.dynamicChildren = qn > 0 ? pt || Fn : null, eh(), qn > 0 && pt && pt.push(e), e;
}
function z(e, t, n, o, i, r) {
  return Pu(
    E(
      e,
      t,
      n,
      o,
      i,
      r,
      !0
    )
  );
}
function We(e, t, n, o, i) {
  return Pu(
    Ie(
      e,
      t,
      n,
      o,
      i,
      !0
    )
  );
}
function Io(e) {
  return e ? e.__v_isVNode === !0 : !1;
}
function ao(e, t) {
  return e.type === t.type && e.key === t.key;
}
const Au = ({ key: e }) => e ?? null, vi = ({
  ref: e,
  ref_key: t,
  ref_for: n
}) => (typeof e == "number" && (e = "" + e), e != null ? Ye(e) || Xe(e) || Ee(e) ? { i: nt, r: e, k: t, f: !!n } : e : null);
function E(e, t = null, n = null, o = 0, i = null, r = e === pe ? 0 : 1, s = !1, l = !1) {
  const a = {
    __v_isVNode: !0,
    __v_skip: !0,
    type: e,
    props: t,
    key: t && Au(t),
    ref: t && vi(t),
    scopeId: nu,
    slotScopeIds: null,
    children: n,
    component: null,
    suspense: null,
    ssContent: null,
    ssFallback: null,
    dirs: null,
    transition: null,
    el: null,
    anchor: null,
    target: null,
    targetStart: null,
    targetAnchor: null,
    staticCount: 0,
    shapeFlag: r,
    patchFlag: o,
    dynamicProps: i,
    dynamicChildren: null,
    appContext: null,
    ctx: nt
  };
  return l ? (Es(a, n), r & 128 && e.normalize(a)) : n && (a.shapeFlag |= Ye(n) ? 8 : 16), qn > 0 && // avoid a block node from tracking itself
  !s && // has current parent block
  pt && // presence of a patch flag indicates this node needs patching on updates.
  // component nodes also should always be patched, because even if the
  // component doesn't need to update, it needs to persist the instance on to
  // the next vnode so that it can be properly unmounted later.
  (a.patchFlag > 0 || r & 6) && // the EVENTS flag is only for hydration and if it is the only flag, the
  // vnode should not be considered dynamic due to handler caching.
  a.patchFlag !== 32 && pt.push(a), a;
}
const Ie = th;
function th(e, t = null, n = null, o = 0, i = null, r = !1) {
  if ((!e || e === fu) && (e = rn), Io(e)) {
    const l = Jn(
      e,
      t,
      !0
      /* mergeRef: true */
    );
    return n && Es(l, n), qn > 0 && !r && pt && (l.shapeFlag & 6 ? pt[pt.indexOf(e)] = l : pt.push(l)), l.patchFlag = -2, l;
  }
  if (uh(e) && (e = e.__vccOpts), t) {
    t = Ur(t);
    let { class: l, style: a } = t;
    l && !Ye(l) && (t.class = Je(l)), Be(a) && (ms(a) && !_e(a) && (a = lt({}, a)), t.style = ot(a));
  }
  const s = Ye(e) ? 1 : $u(e) ? 128 : uf(e) ? 64 : Be(e) ? 4 : Ee(e) ? 2 : 0;
  return E(
    e,
    t,
    n,
    o,
    i,
    s,
    r,
    !0
  );
}
function Ur(e) {
  return e ? ms(e) || bu(e) ? lt({}, e) : e : null;
}
function Jn(e, t, n = !1, o = !1) {
  const { props: i, ref: r, patchFlag: s, children: l, transition: a } = e, u = t ? Cs(i || {}, t) : i, c = {
    __v_isVNode: !0,
    __v_skip: !0,
    type: e.type,
    props: u,
    key: u && Au(u),
    ref: t && t.ref ? (
      // #2078 in the case of <component :is="vnode" ref="extra"/>
      // if the vnode itself already has a ref, cloneVNode will need to merge
      // the refs so the single vnode can be set on multiple refs
      n && r ? _e(r) ? r.concat(vi(t)) : [r, vi(t)] : vi(t)
    ) : r,
    scopeId: e.scopeId,
    slotScopeIds: e.slotScopeIds,
    children: l,
    target: e.target,
    targetStart: e.targetStart,
    targetAnchor: e.targetAnchor,
    staticCount: e.staticCount,
    shapeFlag: e.shapeFlag,
    // if the vnode is cloned with extra props, we can no longer assume its
    // existing patch flag to be reliable and need to add the FULL_PROPS flag.
    // note: preserve flag for fragments since they use the flag for children
    // fast paths only.
    patchFlag: t && e.type !== pe ? s === -1 ? 16 : s | 16 : s,
    dynamicProps: e.dynamicProps,
    dynamicChildren: e.dynamicChildren,
    appContext: e.appContext,
    dirs: e.dirs,
    transition: a,
    // These should technically only be non-null on mounted VNodes. However,
    // they *should* be copied for kept-alive vnodes. So we just always copy
    // them since them being non-null during a mount doesn't affect the logic as
    // they will simply be overwritten.
    component: e.component,
    suspense: e.suspense,
    ssContent: e.ssContent && Jn(e.ssContent),
    ssFallback: e.ssFallback && Jn(e.ssFallback),
    placeholder: e.placeholder,
    el: e.el,
    anchor: e.anchor,
    ctx: e.ctx,
    ce: e.ce
  };
  return a && o && _s(
    c,
    a.clone(c)
  ), c;
}
function Ae(e = " ", t = 0) {
  return Ie(tr, null, e, t);
}
function fl(e, t) {
  const n = Ie(gi, null, e);
  return n.staticCount = t, n;
}
function fe(e = "", t = !1) {
  return t ? (A(), We(rn, null, e)) : Ie(rn, null, e);
}
function Ot(e) {
  return e == null || typeof e == "boolean" ? Ie(rn) : _e(e) ? Ie(
    pe,
    null,
    // #3666, avoid reference pollution when reusing vnode
    e.slice()
  ) : Io(e) ? dn(e) : Ie(tr, null, String(e));
}
function dn(e) {
  return e.el === null && e.patchFlag !== -1 || e.memo ? e : Jn(e);
}
function Es(e, t) {
  let n = 0;
  const { shapeFlag: o } = e;
  if (t == null)
    t = null;
  else if (_e(t))
    n = 16;
  else if (typeof t == "object")
    if (o & 65) {
      const i = t.default;
      i && (i._c && (i._d = !1), Es(e, i()), i._c && (i._d = !0));
      return;
    } else {
      n = 32;
      const i = t._;
      !i && !bu(t) ? t._ctx = nt : i === 3 && nt && (nt.slots._ === 1 ? t._ = 1 : (t._ = 2, e.patchFlag |= 1024));
    }
  else Ee(t) ? (t = { default: t, _ctx: nt }, n = 32) : (t = String(t), o & 64 ? (n = 16, t = [Ae(t)]) : n = 8);
  e.children = t, e.shapeFlag |= n;
}
function Cs(...e) {
  const t = {};
  for (let n = 0; n < e.length; n++) {
    const o = e[n];
    for (const i in o)
      if (i === "class")
        t.class !== o.class && (t.class = Je([t.class, o.class]));
      else if (i === "style")
        t.style = ot([t.style, o.style]);
      else if (Ui(i)) {
        const r = t[i], s = o[i];
        s && r !== s && !(_e(r) && r.includes(s)) && (t[i] = r ? [].concat(r, s) : s);
      } else i !== "" && (t[i] = o[i]);
  }
  return t;
}
function $t(e, t, n, o = null) {
  Lt(e, t, 7, [
    n,
    o
  ]);
}
const nh = yu();
let oh = 0;
function ih(e, t, n) {
  const o = e.type, i = (t ? t.appContext : e.appContext) || nh, r = {
    uid: oh++,
    vnode: e,
    type: o,
    parent: t,
    appContext: i,
    root: null,
    // to be immediately set
    next: null,
    subTree: null,
    // will be set synchronously right after creation
    effect: null,
    update: null,
    // will be set synchronously right after creation
    job: null,
    scope: new Aa(
      !0
      /* detached */
    ),
    render: null,
    proxy: null,
    exposed: null,
    exposeProxy: null,
    withProxy: null,
    provides: t ? t.provides : Object.create(i.provides),
    ids: t ? t.ids : ["", 0, 0],
    accessCache: null,
    renderCache: [],
    // local resolved assets
    components: null,
    directives: null,
    // resolved props and emits options
    propsOptions: Su(o, i),
    emitsOptions: Iu(o, i),
    // emit
    emit: null,
    // to be set immediately
    emitted: null,
    // props default value
    propsDefaults: ze,
    // inheritAttrs
    inheritAttrs: o.inheritAttrs,
    // state
    ctx: ze,
    data: ze,
    props: ze,
    attrs: ze,
    slots: ze,
    refs: ze,
    setupState: ze,
    setupContext: null,
    // suspense related
    suspense: n,
    suspenseId: n ? n.pendingId : 0,
    asyncDep: null,
    asyncResolved: !1,
    // lifecycle hooks
    // not using enums here because it results in computed properties
    isMounted: !1,
    isUnmounted: !1,
    isDeactivated: !1,
    bc: null,
    c: null,
    bm: null,
    m: null,
    bu: null,
    u: null,
    um: null,
    bum: null,
    da: null,
    a: null,
    rtg: null,
    rtc: null,
    ec: null,
    sp: null
  };
  return r.ctx = { _: r }, r.root = t ? t.root : r, r.emit = Xf.bind(null, r), e.ce && e.ce(r), r;
}
let st = null;
const yn = () => st || nt;
let Pi, Gr;
{
  const e = Xi(), t = (n, o) => {
    let i;
    return (i = e[n]) || (i = e[n] = []), i.push(o), (r) => {
      i.length > 1 ? i.forEach((s) => s(r)) : i[0](r);
    };
  };
  Pi = t(
    "__VUE_INSTANCE_SETTERS__",
    (n) => st = n
  ), Gr = t(
    "__VUE_SSR_SETTERS__",
    (n) => $o = n
  );
}
const Yo = (e) => {
  const t = st;
  return Pi(e), e.scope.on(), () => {
    e.scope.off(), Pi(t);
  };
}, hl = () => {
  st && st.scope.off(), Pi(null);
};
function Du(e) {
  return e.vnode.shapeFlag & 4;
}
let $o = !1;
function rh(e, t = !1, n = !1) {
  t && Gr(t);
  const { props: o, children: i } = e.vnode, r = Du(e);
  Af(e, o, r, t), Vf(e, i, n || t);
  const s = r ? sh(e, t) : void 0;
  return t && Gr(!1), s;
}
function sh(e, t) {
  const n = e.type;
  e.accessCache = /* @__PURE__ */ Object.create(null), e.proxy = new Proxy(e.ctx, xf);
  const { setup: o } = n;
  if (o) {
    nn();
    const i = e.setupContext = o.length > 1 ? Ru(e) : null, r = Yo(e), s = Go(
      o,
      e,
      0,
      [
        e.props,
        i
      ]
    ), l = Na(s);
    if (on(), r(), (l || e.sp) && !Wn(e) && su(e), l) {
      if (s.then(hl, hl), t)
        return s.then((a) => {
          pl(e, a);
        }).catch((a) => {
          qi(a, e, 0);
        });
      e.asyncDep = s;
    } else
      pl(e, s);
  } else
    Ou(e);
}
function pl(e, t, n) {
  Ee(t) ? e.type.__ssrInlineRender ? e.ssrRender = t : e.render = t : Be(t) && (e.setupState = Za(t)), Ou(e);
}
function Ou(e, t, n) {
  const o = e.type;
  e.render || (e.render = o.render || Bt);
  {
    const i = Yo(e);
    nn();
    try {
      Nf(e);
    } finally {
      on(), i();
    }
  }
}
const lh = {
  get(e, t) {
    return rt(e, "get", ""), e[t];
  }
};
function Ru(e) {
  const t = (n) => {
    e.exposed = n || {};
  };
  return {
    attrs: new Proxy(e.attrs, lh),
    slots: e.slots,
    emit: e.emit,
    expose: t
  };
}
function nr(e) {
  return e.exposed ? e.exposeProxy || (e.exposeProxy = new Proxy(Za(_o(e.exposed)), {
    get(t, n) {
      if (n in t)
        return t[n];
      if (n in xo)
        return xo[n](e);
    },
    has(t, n) {
      return n in t || n in xo;
    }
  })) : e.proxy;
}
function ah(e, t = !0) {
  return Ee(e) ? e.displayName || e.name : e.name || t && e.__name;
}
function uh(e) {
  return Ee(e) && "__vccOpts" in e;
}
const ve = (e, t) => nf(e, t, $o);
function Oe(e, t, n) {
  try {
    $i(-1);
    const o = arguments.length;
    return o === 2 ? Be(t) && !_e(t) ? Io(t) ? Ie(e, null, [t]) : Ie(e, t) : Ie(e, null, t) : (o > 3 ? n = Array.prototype.slice.call(arguments, 2) : o === 3 && Io(n) && (n = [n]), Ie(e, t, n));
  } finally {
    $i(1);
  }
}
function ch(e, t) {
  const n = e.memo;
  if (n.length != t.length)
    return !1;
  for (let o = 0; o < n.length; o++)
    if (en(n[o], t[o]))
      return !1;
  return qn > 0 && pt && pt.push(e), !0;
}
const dh = "3.5.24";
let Yr;
const gl = typeof window < "u" && window.trustedTypes;
if (gl)
  try {
    Yr = /* @__PURE__ */ gl.createPolicy("vue", {
      createHTML: (e) => e
    });
  } catch {
  }
const Vu = Yr ? (e) => Yr.createHTML(e) : (e) => e, fh = "http://www.w3.org/2000/svg", hh = "http://www.w3.org/1998/Math/MathML", Kt = typeof document < "u" ? document : null, vl = Kt && /* @__PURE__ */ Kt.createElement("template"), ph = {
  insert: (e, t, n) => {
    t.insertBefore(e, n || null);
  },
  remove: (e) => {
    const t = e.parentNode;
    t && t.removeChild(e);
  },
  createElement: (e, t, n, o) => {
    const i = t === "svg" ? Kt.createElementNS(fh, e) : t === "mathml" ? Kt.createElementNS(hh, e) : n ? Kt.createElement(e, { is: n }) : Kt.createElement(e);
    return e === "select" && o && o.multiple != null && i.setAttribute("multiple", o.multiple), i;
  },
  createText: (e) => Kt.createTextNode(e),
  createComment: (e) => Kt.createComment(e),
  setText: (e, t) => {
    e.nodeValue = t;
  },
  setElementText: (e, t) => {
    e.textContent = t;
  },
  parentNode: (e) => e.parentNode,
  nextSibling: (e) => e.nextSibling,
  querySelector: (e) => Kt.querySelector(e),
  setScopeId(e, t) {
    e.setAttribute(t, "");
  },
  // __UNSAFE__
  // Reason: innerHTML.
  // Static content here can only come from compiled templates.
  // As long as the user only uses trusted templates, this is safe.
  insertStaticContent(e, t, n, o, i, r) {
    const s = n ? n.previousSibling : t.lastChild;
    if (i && (i === r || i.nextSibling))
      for (; t.insertBefore(i.cloneNode(!0), n), !(i === r || !(i = i.nextSibling)); )
        ;
    else {
      vl.innerHTML = Vu(
        o === "svg" ? `<svg>${e}</svg>` : o === "mathml" ? `<math>${e}</math>` : e
      );
      const l = vl.content;
      if (o === "svg" || o === "mathml") {
        const a = l.firstChild;
        for (; a.firstChild; )
          l.appendChild(a.firstChild);
        l.removeChild(a);
      }
      t.insertBefore(l, n);
    }
    return [
      // first
      s ? s.nextSibling : t.firstChild,
      // last
      n ? n.previousSibling : t.lastChild
    ];
  }
}, gh = /* @__PURE__ */ Symbol("_vtc");
function vh(e, t, n) {
  const o = e[gh];
  o && (t = (t ? [t, ...o] : [...o]).join(" ")), t == null ? e.removeAttribute("class") : n ? e.setAttribute("class", t) : e.className = t;
}
const ml = /* @__PURE__ */ Symbol("_vod"), mh = /* @__PURE__ */ Symbol("_vsh"), yh = /* @__PURE__ */ Symbol(""), _h = /(?:^|;)\s*display\s*:/;
function wh(e, t, n) {
  const o = e.style, i = Ye(n);
  let r = !1;
  if (n && !i) {
    if (t)
      if (Ye(t))
        for (const s of t.split(";")) {
          const l = s.slice(0, s.indexOf(":")).trim();
          n[l] == null && mi(o, l, "");
        }
      else
        for (const s in t)
          n[s] == null && mi(o, s, "");
    for (const s in n)
      s === "display" && (r = !0), mi(o, s, n[s]);
  } else if (i) {
    if (t !== n) {
      const s = o[yh];
      s && (n += ";" + s), o.cssText = n, r = _h.test(n);
    }
  } else t && e.removeAttribute("style");
  ml in e && (e[ml] = r ? o.display : "", e[mh] && (o.display = "none"));
}
const yl = /\s*!important$/;
function mi(e, t, n) {
  if (_e(n))
    n.forEach((o) => mi(e, t, o));
  else if (n == null && (n = ""), t.startsWith("--"))
    e.setProperty(t, n);
  else {
    const o = bh(e, t);
    yl.test(n) ? e.setProperty(
      On(o),
      n.replace(yl, ""),
      "important"
    ) : e[o] = n;
  }
}
const _l = ["Webkit", "Moz", "ms"], xr = {};
function bh(e, t) {
  const n = xr[t];
  if (n)
    return n;
  let o = St(t);
  if (o !== "filter" && o in e)
    return xr[t] = o;
  o = Yi(o);
  for (let i = 0; i < _l.length; i++) {
    const r = _l[i] + o;
    if (r in e)
      return xr[t] = r;
  }
  return t;
}
const wl = "http://www.w3.org/1999/xlink";
function bl(e, t, n, o, i, r = Nd(t)) {
  o && t.startsWith("xlink:") ? n == null ? e.removeAttributeNS(wl, t.slice(6, t.length)) : e.setAttributeNS(wl, t, n) : n == null || r && !Ia(n) ? e.removeAttribute(t) : e.setAttribute(
    t,
    r ? "" : kt(n) ? String(n) : n
  );
}
function xl(e, t, n, o, i) {
  if (t === "innerHTML" || t === "textContent") {
    n != null && (e[t] = t === "innerHTML" ? Vu(n) : n);
    return;
  }
  const r = e.tagName;
  if (t === "value" && r !== "PROGRESS" && // custom elements may use _value internally
  !r.includes("-")) {
    const l = r === "OPTION" ? e.getAttribute("value") || "" : e.value, a = n == null ? (
      // #11647: value should be set as empty string for null and undefined,
      // but <input type="checkbox"> should be set as 'on'.
      e.type === "checkbox" ? "on" : ""
    ) : String(n);
    (l !== a || !("_value" in e)) && (e.value = a), n == null && e.removeAttribute(t), e._value = n;
    return;
  }
  let s = !1;
  if (n === "" || n == null) {
    const l = typeof e[t];
    l === "boolean" ? n = Ia(n) : n == null && l === "string" ? (n = "", s = !0) : l === "number" && (n = 0, s = !0);
  }
  try {
    e[t] = n;
  } catch {
  }
  s && e.removeAttribute(i || t);
}
function hn(e, t, n, o) {
  e.addEventListener(t, n, o);
}
function xh(e, t, n, o) {
  e.removeEventListener(t, n, o);
}
const Sl = /* @__PURE__ */ Symbol("_vei");
function Sh(e, t, n, o, i = null) {
  const r = e[Sl] || (e[Sl] = {}), s = r[t];
  if (o && s)
    s.value = o;
  else {
    const [l, a] = Eh(t);
    if (o) {
      const u = r[t] = kh(
        o,
        i
      );
      hn(e, l, u, a);
    } else s && (xh(e, l, s, a), r[t] = void 0);
  }
}
const El = /(?:Once|Passive|Capture)$/;
function Eh(e) {
  let t;
  if (El.test(e)) {
    t = {};
    let o;
    for (; o = e.match(El); )
      e = e.slice(0, e.length - o[0].length), t[o[0].toLowerCase()] = !0;
  }
  return [e[2] === ":" ? e.slice(3) : On(e.slice(2)), t];
}
let Sr = 0;
const Ch = /* @__PURE__ */ Promise.resolve(), Nh = () => Sr || (Ch.then(() => Sr = 0), Sr = Date.now());
function kh(e, t) {
  const n = (o) => {
    if (!o._vts)
      o._vts = Date.now();
    else if (o._vts <= n.attached)
      return;
    Lt(
      Th(o, n.value),
      t,
      5,
      [o]
    );
  };
  return n.value = e, n.attached = Nh(), n;
}
function Th(e, t) {
  if (_e(t)) {
    const n = e.stopImmediatePropagation;
    return e.stopImmediatePropagation = () => {
      n.call(e), e._stopped = !0;
    }, t.map(
      (o) => (i) => !i._stopped && o && o(i)
    );
  } else
    return t;
}
const Cl = (e) => e.charCodeAt(0) === 111 && e.charCodeAt(1) === 110 && // lowercase letter
e.charCodeAt(2) > 96 && e.charCodeAt(2) < 123, Mh = (e, t, n, o, i, r) => {
  const s = i === "svg";
  t === "class" ? vh(e, o, s) : t === "style" ? wh(e, n, o) : Ui(t) ? ls(t) || Sh(e, t, n, o, r) : (t[0] === "." ? (t = t.slice(1), !0) : t[0] === "^" ? (t = t.slice(1), !1) : Ih(e, t, o, s)) ? (xl(e, t, o), !e.tagName.includes("-") && (t === "value" || t === "checked" || t === "selected") && bl(e, t, o, s, r, t !== "value")) : /* #11081 force set props for possible async custom element */ e._isVueCE && (/[A-Z]/.test(t) || !Ye(o)) ? xl(e, St(t), o, r, t) : (t === "true-value" ? e._trueValue = o : t === "false-value" && (e._falseValue = o), bl(e, t, o, s));
};
function Ih(e, t, n, o) {
  if (o)
    return !!(t === "innerHTML" || t === "textContent" || t in e && Cl(t) && Ee(n));
  if (t === "spellcheck" || t === "draggable" || t === "translate" || t === "autocorrect" || t === "sandbox" && e.tagName === "IFRAME" || t === "form" || t === "list" && e.tagName === "INPUT" || t === "type" && e.tagName === "TEXTAREA")
    return !1;
  if (t === "width" || t === "height") {
    const i = e.tagName;
    if (i === "IMG" || i === "VIDEO" || i === "CANVAS" || i === "SOURCE")
      return !1;
  }
  return Cl(t) && Ye(n) ? !1 : t in e;
}
const Qn = (e) => {
  const t = e.props["onUpdate:modelValue"] || !1;
  return _e(t) ? (n) => fi(t, n) : t;
};
function $h(e) {
  e.target.composing = !0;
}
function Nl(e) {
  const t = e.target;
  t.composing && (t.composing = !1, t.dispatchEvent(new Event("input")));
}
const tn = /* @__PURE__ */ Symbol("_assign");
function kl(e, t, n) {
  return t && (e = e.trim()), n && (e = Wi(e)), e;
}
const Pt = {
  created(e, { modifiers: { lazy: t, trim: n, number: o } }, i) {
    e[tn] = Qn(i);
    const r = o || i.props && i.props.type === "number";
    hn(e, t ? "change" : "input", (s) => {
      s.target.composing || e[tn](kl(e.value, n, r));
    }), (n || r) && hn(e, "change", () => {
      e.value = kl(e.value, n, r);
    }), t || (hn(e, "compositionstart", $h), hn(e, "compositionend", Nl), hn(e, "change", Nl));
  },
  // set value on mounted so it's after min/max for type="range"
  mounted(e, { value: t }) {
    e.value = t ?? "";
  },
  beforeUpdate(e, { value: t, oldValue: n, modifiers: { lazy: o, trim: i, number: r } }, s) {
    if (e[tn] = Qn(s), e.composing) return;
    const l = (r || e.type === "number") && !/^0\d/.test(e.value) ? Wi(e.value) : e.value, a = t ?? "";
    l !== a && (document.activeElement === e && e.type !== "range" && (o && t === n || i && e.value.trim() === a) || (e.value = a));
  }
}, Tl = {
  // #4096 array checkboxes need to be deep traversed
  deep: !0,
  created(e, t, n) {
    e[tn] = Qn(n), hn(e, "change", () => {
      const o = e._modelValue, i = Po(e), r = e.checked, s = e[tn];
      if (_e(o)) {
        const l = cs(o, i), a = l !== -1;
        if (r && !a)
          s(o.concat(i));
        else if (!r && a) {
          const u = [...o];
          u.splice(l, 1), s(u);
        }
      } else if (ro(o)) {
        const l = new Set(o);
        r ? l.add(i) : l.delete(i), s(l);
      } else
        s(Bu(e, r));
    });
  },
  // set initial checked on mount to wait for true-value/false-value
  mounted: Ml,
  beforeUpdate(e, t, n) {
    e[tn] = Qn(n), Ml(e, t, n);
  }
};
function Ml(e, { value: t, oldValue: n }, o) {
  e._modelValue = t;
  let i;
  if (_e(t))
    i = cs(t, o.props.value) > -1;
  else if (ro(t))
    i = t.has(o.props.value);
  else {
    if (t === n) return;
    i = Uo(t, Bu(e, !0));
  }
  e.checked !== i && (e.checked = i);
}
const Sn = {
  // <select multiple> value need to be deep traversed
  deep: !0,
  created(e, { value: t, modifiers: { number: n } }, o) {
    const i = ro(t);
    hn(e, "change", () => {
      const r = Array.prototype.filter.call(e.options, (s) => s.selected).map(
        (s) => n ? Wi(Po(s)) : Po(s)
      );
      e[tn](
        e.multiple ? i ? new Set(r) : r : r[0]
      ), e._assigning = !0, xt(() => {
        e._assigning = !1;
      });
    }), e[tn] = Qn(o);
  },
  // set value in mounted & updated because <select> relies on its children
  // <option>s.
  mounted(e, { value: t }) {
    Il(e, t);
  },
  beforeUpdate(e, t, n) {
    e[tn] = Qn(n);
  },
  updated(e, { value: t }) {
    e._assigning || Il(e, t);
  }
};
function Il(e, t) {
  const n = e.multiple, o = _e(t);
  if (!(n && !o && !ro(t))) {
    for (let i = 0, r = e.options.length; i < r; i++) {
      const s = e.options[i], l = Po(s);
      if (n)
        if (o) {
          const a = typeof l;
          a === "string" || a === "number" ? s.selected = t.some((u) => String(u) === String(l)) : s.selected = cs(t, l) > -1;
        } else
          s.selected = t.has(l);
      else if (Uo(Po(s), t)) {
        e.selectedIndex !== i && (e.selectedIndex = i);
        return;
      }
    }
    !n && e.selectedIndex !== -1 && (e.selectedIndex = -1);
  }
}
function Po(e) {
  return "_value" in e ? e._value : e.value;
}
function Bu(e, t) {
  const n = t ? "_trueValue" : "_falseValue";
  return n in e ? e[n] : t;
}
const Ph = ["ctrl", "shift", "alt", "meta"], Ah = {
  stop: (e) => e.stopPropagation(),
  prevent: (e) => e.preventDefault(),
  self: (e) => e.target !== e.currentTarget,
  ctrl: (e) => !e.ctrlKey,
  shift: (e) => !e.shiftKey,
  alt: (e) => !e.altKey,
  meta: (e) => !e.metaKey,
  left: (e) => "button" in e && e.button !== 0,
  middle: (e) => "button" in e && e.button !== 1,
  right: (e) => "button" in e && e.button !== 2,
  exact: (e, t) => Ph.some((n) => e[`${n}Key`] && !t.includes(n))
}, Dh = (e, t) => {
  const n = e._withMods || (e._withMods = {}), o = t.join(".");
  return n[o] || (n[o] = ((i, ...r) => {
    for (let s = 0; s < t.length; s++) {
      const l = Ah[t[s]];
      if (l && l(i, t)) return;
    }
    return e(i, ...r);
  }));
}, Oh = /* @__PURE__ */ lt({ patchProp: Mh }, ph);
let $l;
function Rh() {
  return $l || ($l = zf(Oh));
}
const Vh = ((...e) => {
  const t = Rh().createApp(...e), { mount: n } = t;
  return t.mount = (o) => {
    const i = zh(o);
    if (!i) return;
    const r = t._component;
    !Ee(r) && !r.render && !r.template && (r.template = i.innerHTML), i.nodeType === 1 && (i.textContent = "");
    const s = n(i, !1, Bh(i));
    return i instanceof Element && (i.removeAttribute("v-cloak"), i.setAttribute("data-v-app", "")), s;
  }, t;
});
function Bh(e) {
  if (e instanceof SVGElement)
    return "svg";
  if (typeof MathMLElement == "function" && e instanceof MathMLElement)
    return "mathml";
}
function zh(e) {
  return Ye(e) ? document.querySelector(e) : e;
}
function Ao(e) {
  return ds() ? (hi(e), !0) : !1;
}
function qt(e) {
  return typeof e == "function" ? e() : se(e);
}
const Hh = typeof window < "u" && typeof document < "u", Lh = (e) => typeof e < "u", Fh = Object.prototype.toString, Uh = (e) => Fh.call(e) === "[object Object]", Gh = () => {
};
function Yh(e, t) {
  function n(...o) {
    return new Promise((i, r) => {
      Promise.resolve(e(() => t.apply(this, o), { fn: t, thisArg: this, args: o })).then(i).catch(r);
    });
  }
  return n;
}
const zu = (e) => e();
function Wh(e = zu) {
  const t = ye(!0);
  function n() {
    t.value = !1;
  }
  function o() {
    t.value = !0;
  }
  const i = (...r) => {
    t.value && e(...r);
  };
  return { isActive: Ei(t), pause: n, resume: o, eventFilter: i };
}
function Pl(e, t = !1, n = "Timeout") {
  return new Promise((o, i) => {
    setTimeout(t ? () => i(n) : o, e);
  });
}
function Xh(e, t, n = {}) {
  const {
    eventFilter: o = zu,
    ...i
  } = n;
  return Me(
    e,
    Yh(
      o,
      t
    ),
    i
  );
}
function Bn(e, t, n = {}) {
  const {
    eventFilter: o,
    ...i
  } = n, { eventFilter: r, pause: s, resume: l, isActive: a } = Wh(o);
  return { stop: Xh(
    e,
    t,
    {
      ...i,
      eventFilter: r
    }
  ), pause: s, resume: l, isActive: a };
}
function Kh(e, t = {}) {
  if (!Xe(e))
    return Jd(e);
  const n = Array.isArray(e.value) ? Array.from({ length: e.value.length }) : {};
  for (const o in e.value)
    n[o] = qd(() => ({
      get() {
        return e.value[o];
      },
      set(i) {
        var r;
        if ((r = qt(t.replaceRef)) != null ? r : !0)
          if (Array.isArray(e.value)) {
            const l = [...e.value];
            l[o] = i, e.value = l;
          } else {
            const l = { ...e.value, [o]: i };
            Object.setPrototypeOf(l, Object.getPrototypeOf(e.value)), e.value = l;
          }
        else
          e.value[o] = i;
      }
    }));
  return n;
}
function Wr(e, t = !1) {
  function n(d, { flush: v = "sync", deep: y = !1, timeout: k, throwOnTimeout: C } = {}) {
    let I = null;
    const V = [new Promise((S) => {
      I = Me(
        e,
        (N) => {
          d(N) !== t && (I?.(), S(N));
        },
        {
          flush: v,
          deep: y,
          immediate: !0
        }
      );
    })];
    return k != null && V.push(
      Pl(k, C).then(() => qt(e)).finally(() => I?.())
    ), Promise.race(V);
  }
  function o(d, v) {
    if (!Xe(d))
      return n((N) => N === d, v);
    const { flush: y = "sync", deep: k = !1, timeout: C, throwOnTimeout: I } = v ?? {};
    let $ = null;
    const S = [new Promise((N) => {
      $ = Me(
        [e, d],
        ([Y, Z]) => {
          t !== (Y === Z) && ($?.(), N(Y));
        },
        {
          flush: y,
          deep: k,
          immediate: !0
        }
      );
    })];
    return C != null && S.push(
      Pl(C, I).then(() => qt(e)).finally(() => ($?.(), qt(e)))
    ), Promise.race(S);
  }
  function i(d) {
    return n((v) => !!v, d);
  }
  function r(d) {
    return o(null, d);
  }
  function s(d) {
    return o(void 0, d);
  }
  function l(d) {
    return n(Number.isNaN, d);
  }
  function a(d, v) {
    return n((y) => {
      const k = Array.from(y);
      return k.includes(d) || k.includes(qt(d));
    }, v);
  }
  function u(d) {
    return c(1, d);
  }
  function c(d = 1, v) {
    let y = -1;
    return n(() => (y += 1, y >= d), v);
  }
  return Array.isArray(qt(e)) ? {
    toMatch: n,
    toContains: a,
    changed: u,
    changedTimes: c,
    get not() {
      return Wr(e, !t);
    }
  } : {
    toMatch: n,
    toBe: o,
    toBeTruthy: i,
    toBeNull: r,
    toBeNaN: l,
    toBeUndefined: s,
    changed: u,
    changedTimes: c,
    get not() {
      return Wr(e, !t);
    }
  };
}
function Xr(e) {
  return Wr(e);
}
function jh(e) {
  var t;
  const n = qt(e);
  return (t = n?.$el) != null ? t : n;
}
const Hu = Hh ? window : void 0;
function Lu(...e) {
  let t, n, o, i;
  if (typeof e[0] == "string" || Array.isArray(e[0]) ? ([n, o, i] = e, t = Hu) : [t, n, o, i] = e, !t)
    return Gh;
  Array.isArray(n) || (n = [n]), Array.isArray(o) || (o = [o]);
  const r = [], s = () => {
    r.forEach((c) => c()), r.length = 0;
  }, l = (c, d, v, y) => (c.addEventListener(d, v, y), () => c.removeEventListener(d, v, y)), a = Me(
    () => [jh(t), qt(i)],
    ([c, d]) => {
      if (s(), !c)
        return;
      const v = Uh(d) ? { ...d } : d;
      r.push(
        ...n.flatMap((y) => o.map((k) => l(c, y, k, v)))
      );
    },
    { immediate: !0, flush: "post" }
  ), u = () => {
    a(), s();
  };
  return Ao(u), u;
}
function Zh(e) {
  return typeof e == "function" ? e : typeof e == "string" ? (t) => t.key === e : Array.isArray(e) ? (t) => e.includes(t.key) : () => !0;
}
function Al(...e) {
  let t, n, o = {};
  e.length === 3 ? (t = e[0], n = e[1], o = e[2]) : e.length === 2 ? typeof e[1] == "object" ? (t = !0, n = e[0], o = e[1]) : (t = e[0], n = e[1]) : (t = !0, n = e[0]);
  const {
    target: i = Hu,
    eventName: r = "keydown",
    passive: s = !1,
    dedupe: l = !1
  } = o, a = Zh(t);
  return Lu(i, r, (c) => {
    c.repeat && qt(l) || a(c) && n(c);
  }, s);
}
function qh(e) {
  return JSON.parse(JSON.stringify(e));
}
function Er(e, t, n, o = {}) {
  var i, r, s;
  const {
    clone: l = !1,
    passive: a = !1,
    eventName: u,
    deep: c = !1,
    defaultValue: d,
    shouldEmit: v
  } = o, y = yn(), k = n || y?.emit || ((i = y?.$emit) == null ? void 0 : i.bind(y)) || ((s = (r = y?.proxy) == null ? void 0 : r.$emit) == null ? void 0 : s.bind(y?.proxy));
  let C = u;
  t || (t = "modelValue"), C = C || `update:${t.toString()}`;
  const I = (S) => l ? typeof l == "function" ? l(S) : qh(S) : S, $ = () => Lh(e[t]) ? I(e[t]) : d, V = (S) => {
    v ? v(S) && k(C, S) : k(C, S);
  };
  if (a) {
    const S = $(), N = ye(S);
    let Y = !1;
    return Me(
      () => e[t],
      (Z) => {
        Y || (Y = !0, N.value = I(Z), xt(() => Y = !1));
      }
    ), Me(
      N,
      (Z) => {
        !Y && (Z !== e[t] || c) && V(Z);
      },
      { deep: c }
    ), N;
  } else
    return ve({
      get() {
        return $();
      },
      set(S) {
        V(S);
      }
    });
}
var Jh = { value: () => {
} };
function or() {
  for (var e = 0, t = arguments.length, n = {}, o; e < t; ++e) {
    if (!(o = arguments[e] + "") || o in n || /[\s.]/.test(o))
      throw new Error("illegal type: " + o);
    n[o] = [];
  }
  return new yi(n);
}
function yi(e) {
  this._ = e;
}
function Qh(e, t) {
  return e.trim().split(/^|\s+/).map(function(n) {
    var o = "", i = n.indexOf(".");
    if (i >= 0 && (o = n.slice(i + 1), n = n.slice(0, i)), n && !t.hasOwnProperty(n))
      throw new Error("unknown type: " + n);
    return { type: n, name: o };
  });
}
yi.prototype = or.prototype = {
  constructor: yi,
  on: function(e, t) {
    var n = this._, o = Qh(e + "", n), i, r = -1, s = o.length;
    if (arguments.length < 2) {
      for (; ++r < s; )
        if ((i = (e = o[r]).type) && (i = ep(n[i], e.name)))
          return i;
      return;
    }
    if (t != null && typeof t != "function")
      throw new Error("invalid callback: " + t);
    for (; ++r < s; )
      if (i = (e = o[r]).type)
        n[i] = Dl(n[i], e.name, t);
      else if (t == null)
        for (i in n)
          n[i] = Dl(n[i], e.name, null);
    return this;
  },
  copy: function() {
    var e = {}, t = this._;
    for (var n in t)
      e[n] = t[n].slice();
    return new yi(e);
  },
  call: function(e, t) {
    if ((i = arguments.length - 2) > 0)
      for (var n = new Array(i), o = 0, i, r; o < i; ++o)
        n[o] = arguments[o + 2];
    if (!this._.hasOwnProperty(e))
      throw new Error("unknown type: " + e);
    for (r = this._[e], o = 0, i = r.length; o < i; ++o)
      r[o].value.apply(t, n);
  },
  apply: function(e, t, n) {
    if (!this._.hasOwnProperty(e))
      throw new Error("unknown type: " + e);
    for (var o = this._[e], i = 0, r = o.length; i < r; ++i)
      o[i].value.apply(t, n);
  }
};
function ep(e, t) {
  for (var n = 0, o = e.length, i; n < o; ++n)
    if ((i = e[n]).name === t)
      return i.value;
}
function Dl(e, t, n) {
  for (var o = 0, i = e.length; o < i; ++o)
    if (e[o].name === t) {
      e[o] = Jh, e = e.slice(0, o).concat(e.slice(o + 1));
      break;
    }
  return n != null && e.push({ name: t, value: n }), e;
}
var Kr = "http://www.w3.org/1999/xhtml";
const Ol = {
  svg: "http://www.w3.org/2000/svg",
  xhtml: Kr,
  xlink: "http://www.w3.org/1999/xlink",
  xml: "http://www.w3.org/XML/1998/namespace",
  xmlns: "http://www.w3.org/2000/xmlns/"
};
function ir(e) {
  var t = e += "", n = t.indexOf(":");
  return n >= 0 && (t = e.slice(0, n)) !== "xmlns" && (e = e.slice(n + 1)), Ol.hasOwnProperty(t) ? { space: Ol[t], local: e } : e;
}
function tp(e) {
  return function() {
    var t = this.ownerDocument, n = this.namespaceURI;
    return n === Kr && t.documentElement.namespaceURI === Kr ? t.createElement(e) : t.createElementNS(n, e);
  };
}
function np(e) {
  return function() {
    return this.ownerDocument.createElementNS(e.space, e.local);
  };
}
function Fu(e) {
  var t = ir(e);
  return (t.local ? np : tp)(t);
}
function op() {
}
function Ns(e) {
  return e == null ? op : function() {
    return this.querySelector(e);
  };
}
function ip(e) {
  typeof e != "function" && (e = Ns(e));
  for (var t = this._groups, n = t.length, o = new Array(n), i = 0; i < n; ++i)
    for (var r = t[i], s = r.length, l = o[i] = new Array(s), a, u, c = 0; c < s; ++c)
      (a = r[c]) && (u = e.call(a, a.__data__, c, r)) && ("__data__" in a && (u.__data__ = a.__data__), l[c] = u);
  return new wt(o, this._parents);
}
function rp(e) {
  return e == null ? [] : Array.isArray(e) ? e : Array.from(e);
}
function sp() {
  return [];
}
function Uu(e) {
  return e == null ? sp : function() {
    return this.querySelectorAll(e);
  };
}
function lp(e) {
  return function() {
    return rp(e.apply(this, arguments));
  };
}
function ap(e) {
  typeof e == "function" ? e = lp(e) : e = Uu(e);
  for (var t = this._groups, n = t.length, o = [], i = [], r = 0; r < n; ++r)
    for (var s = t[r], l = s.length, a, u = 0; u < l; ++u)
      (a = s[u]) && (o.push(e.call(a, a.__data__, u, s)), i.push(a));
  return new wt(o, i);
}
function Gu(e) {
  return function() {
    return this.matches(e);
  };
}
function Yu(e) {
  return function(t) {
    return t.matches(e);
  };
}
var up = Array.prototype.find;
function cp(e) {
  return function() {
    return up.call(this.children, e);
  };
}
function dp() {
  return this.firstElementChild;
}
function fp(e) {
  return this.select(e == null ? dp : cp(typeof e == "function" ? e : Yu(e)));
}
var hp = Array.prototype.filter;
function pp() {
  return Array.from(this.children);
}
function gp(e) {
  return function() {
    return hp.call(this.children, e);
  };
}
function vp(e) {
  return this.selectAll(e == null ? pp : gp(typeof e == "function" ? e : Yu(e)));
}
function mp(e) {
  typeof e != "function" && (e = Gu(e));
  for (var t = this._groups, n = t.length, o = new Array(n), i = 0; i < n; ++i)
    for (var r = t[i], s = r.length, l = o[i] = [], a, u = 0; u < s; ++u)
      (a = r[u]) && e.call(a, a.__data__, u, r) && l.push(a);
  return new wt(o, this._parents);
}
function Wu(e) {
  return new Array(e.length);
}
function yp() {
  return new wt(this._enter || this._groups.map(Wu), this._parents);
}
function Ai(e, t) {
  this.ownerDocument = e.ownerDocument, this.namespaceURI = e.namespaceURI, this._next = null, this._parent = e, this.__data__ = t;
}
Ai.prototype = {
  constructor: Ai,
  appendChild: function(e) {
    return this._parent.insertBefore(e, this._next);
  },
  insertBefore: function(e, t) {
    return this._parent.insertBefore(e, t);
  },
  querySelector: function(e) {
    return this._parent.querySelector(e);
  },
  querySelectorAll: function(e) {
    return this._parent.querySelectorAll(e);
  }
};
function _p(e) {
  return function() {
    return e;
  };
}
function wp(e, t, n, o, i, r) {
  for (var s = 0, l, a = t.length, u = r.length; s < u; ++s)
    (l = t[s]) ? (l.__data__ = r[s], o[s] = l) : n[s] = new Ai(e, r[s]);
  for (; s < a; ++s)
    (l = t[s]) && (i[s] = l);
}
function bp(e, t, n, o, i, r, s) {
  var l, a, u = /* @__PURE__ */ new Map(), c = t.length, d = r.length, v = new Array(c), y;
  for (l = 0; l < c; ++l)
    (a = t[l]) && (v[l] = y = s.call(a, a.__data__, l, t) + "", u.has(y) ? i[l] = a : u.set(y, a));
  for (l = 0; l < d; ++l)
    y = s.call(e, r[l], l, r) + "", (a = u.get(y)) ? (o[l] = a, a.__data__ = r[l], u.delete(y)) : n[l] = new Ai(e, r[l]);
  for (l = 0; l < c; ++l)
    (a = t[l]) && u.get(v[l]) === a && (i[l] = a);
}
function xp(e) {
  return e.__data__;
}
function Sp(e, t) {
  if (!arguments.length)
    return Array.from(this, xp);
  var n = t ? bp : wp, o = this._parents, i = this._groups;
  typeof e != "function" && (e = _p(e));
  for (var r = i.length, s = new Array(r), l = new Array(r), a = new Array(r), u = 0; u < r; ++u) {
    var c = o[u], d = i[u], v = d.length, y = Ep(e.call(c, c && c.__data__, u, o)), k = y.length, C = l[u] = new Array(k), I = s[u] = new Array(k), $ = a[u] = new Array(v);
    n(c, d, C, I, $, y, t);
    for (var V = 0, S = 0, N, Y; V < k; ++V)
      if (N = C[V]) {
        for (V >= S && (S = V + 1); !(Y = I[S]) && ++S < k; )
          ;
        N._next = Y || null;
      }
  }
  return s = new wt(s, o), s._enter = l, s._exit = a, s;
}
function Ep(e) {
  return typeof e == "object" && "length" in e ? e : Array.from(e);
}
function Cp() {
  return new wt(this._exit || this._groups.map(Wu), this._parents);
}
function Np(e, t, n) {
  var o = this.enter(), i = this, r = this.exit();
  return typeof e == "function" ? (o = e(o), o && (o = o.selection())) : o = o.append(e + ""), t != null && (i = t(i), i && (i = i.selection())), n == null ? r.remove() : n(r), o && i ? o.merge(i).order() : i;
}
function kp(e) {
  for (var t = e.selection ? e.selection() : e, n = this._groups, o = t._groups, i = n.length, r = o.length, s = Math.min(i, r), l = new Array(i), a = 0; a < s; ++a)
    for (var u = n[a], c = o[a], d = u.length, v = l[a] = new Array(d), y, k = 0; k < d; ++k)
      (y = u[k] || c[k]) && (v[k] = y);
  for (; a < i; ++a)
    l[a] = n[a];
  return new wt(l, this._parents);
}
function Tp() {
  for (var e = this._groups, t = -1, n = e.length; ++t < n; )
    for (var o = e[t], i = o.length - 1, r = o[i], s; --i >= 0; )
      (s = o[i]) && (r && s.compareDocumentPosition(r) ^ 4 && r.parentNode.insertBefore(s, r), r = s);
  return this;
}
function Mp(e) {
  e || (e = Ip);
  function t(d, v) {
    return d && v ? e(d.__data__, v.__data__) : !d - !v;
  }
  for (var n = this._groups, o = n.length, i = new Array(o), r = 0; r < o; ++r) {
    for (var s = n[r], l = s.length, a = i[r] = new Array(l), u, c = 0; c < l; ++c)
      (u = s[c]) && (a[c] = u);
    a.sort(t);
  }
  return new wt(i, this._parents).order();
}
function Ip(e, t) {
  return e < t ? -1 : e > t ? 1 : e >= t ? 0 : NaN;
}
function $p() {
  var e = arguments[0];
  return arguments[0] = this, e.apply(null, arguments), this;
}
function Pp() {
  return Array.from(this);
}
function Ap() {
  for (var e = this._groups, t = 0, n = e.length; t < n; ++t)
    for (var o = e[t], i = 0, r = o.length; i < r; ++i) {
      var s = o[i];
      if (s)
        return s;
    }
  return null;
}
function Dp() {
  let e = 0;
  for (const t of this)
    ++e;
  return e;
}
function Op() {
  return !this.node();
}
function Rp(e) {
  for (var t = this._groups, n = 0, o = t.length; n < o; ++n)
    for (var i = t[n], r = 0, s = i.length, l; r < s; ++r)
      (l = i[r]) && e.call(l, l.__data__, r, i);
  return this;
}
function Vp(e) {
  return function() {
    this.removeAttribute(e);
  };
}
function Bp(e) {
  return function() {
    this.removeAttributeNS(e.space, e.local);
  };
}
function zp(e, t) {
  return function() {
    this.setAttribute(e, t);
  };
}
function Hp(e, t) {
  return function() {
    this.setAttributeNS(e.space, e.local, t);
  };
}
function Lp(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    n == null ? this.removeAttribute(e) : this.setAttribute(e, n);
  };
}
function Fp(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    n == null ? this.removeAttributeNS(e.space, e.local) : this.setAttributeNS(e.space, e.local, n);
  };
}
function Up(e, t) {
  var n = ir(e);
  if (arguments.length < 2) {
    var o = this.node();
    return n.local ? o.getAttributeNS(n.space, n.local) : o.getAttribute(n);
  }
  return this.each((t == null ? n.local ? Bp : Vp : typeof t == "function" ? n.local ? Fp : Lp : n.local ? Hp : zp)(n, t));
}
function Xu(e) {
  return e.ownerDocument && e.ownerDocument.defaultView || e.document && e || e.defaultView;
}
function Gp(e) {
  return function() {
    this.style.removeProperty(e);
  };
}
function Yp(e, t, n) {
  return function() {
    this.style.setProperty(e, t, n);
  };
}
function Wp(e, t, n) {
  return function() {
    var o = t.apply(this, arguments);
    o == null ? this.style.removeProperty(e) : this.style.setProperty(e, o, n);
  };
}
function Xp(e, t, n) {
  return arguments.length > 1 ? this.each((t == null ? Gp : typeof t == "function" ? Wp : Yp)(e, t, n ?? "")) : eo(this.node(), e);
}
function eo(e, t) {
  return e.style.getPropertyValue(t) || Xu(e).getComputedStyle(e, null).getPropertyValue(t);
}
function Kp(e) {
  return function() {
    delete this[e];
  };
}
function jp(e, t) {
  return function() {
    this[e] = t;
  };
}
function Zp(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    n == null ? delete this[e] : this[e] = n;
  };
}
function qp(e, t) {
  return arguments.length > 1 ? this.each((t == null ? Kp : typeof t == "function" ? Zp : jp)(e, t)) : this.node()[e];
}
function Ku(e) {
  return e.trim().split(/^|\s+/);
}
function ks(e) {
  return e.classList || new ju(e);
}
function ju(e) {
  this._node = e, this._names = Ku(e.getAttribute("class") || "");
}
ju.prototype = {
  add: function(e) {
    var t = this._names.indexOf(e);
    t < 0 && (this._names.push(e), this._node.setAttribute("class", this._names.join(" ")));
  },
  remove: function(e) {
    var t = this._names.indexOf(e);
    t >= 0 && (this._names.splice(t, 1), this._node.setAttribute("class", this._names.join(" ")));
  },
  contains: function(e) {
    return this._names.indexOf(e) >= 0;
  }
};
function Zu(e, t) {
  for (var n = ks(e), o = -1, i = t.length; ++o < i; )
    n.add(t[o]);
}
function qu(e, t) {
  for (var n = ks(e), o = -1, i = t.length; ++o < i; )
    n.remove(t[o]);
}
function Jp(e) {
  return function() {
    Zu(this, e);
  };
}
function Qp(e) {
  return function() {
    qu(this, e);
  };
}
function eg(e, t) {
  return function() {
    (t.apply(this, arguments) ? Zu : qu)(this, e);
  };
}
function tg(e, t) {
  var n = Ku(e + "");
  if (arguments.length < 2) {
    for (var o = ks(this.node()), i = -1, r = n.length; ++i < r; )
      if (!o.contains(n[i]))
        return !1;
    return !0;
  }
  return this.each((typeof t == "function" ? eg : t ? Jp : Qp)(n, t));
}
function ng() {
  this.textContent = "";
}
function og(e) {
  return function() {
    this.textContent = e;
  };
}
function ig(e) {
  return function() {
    var t = e.apply(this, arguments);
    this.textContent = t ?? "";
  };
}
function rg(e) {
  return arguments.length ? this.each(e == null ? ng : (typeof e == "function" ? ig : og)(e)) : this.node().textContent;
}
function sg() {
  this.innerHTML = "";
}
function lg(e) {
  return function() {
    this.innerHTML = e;
  };
}
function ag(e) {
  return function() {
    var t = e.apply(this, arguments);
    this.innerHTML = t ?? "";
  };
}
function ug(e) {
  return arguments.length ? this.each(e == null ? sg : (typeof e == "function" ? ag : lg)(e)) : this.node().innerHTML;
}
function cg() {
  this.nextSibling && this.parentNode.appendChild(this);
}
function dg() {
  return this.each(cg);
}
function fg() {
  this.previousSibling && this.parentNode.insertBefore(this, this.parentNode.firstChild);
}
function hg() {
  return this.each(fg);
}
function pg(e) {
  var t = typeof e == "function" ? e : Fu(e);
  return this.select(function() {
    return this.appendChild(t.apply(this, arguments));
  });
}
function gg() {
  return null;
}
function vg(e, t) {
  var n = typeof e == "function" ? e : Fu(e), o = t == null ? gg : typeof t == "function" ? t : Ns(t);
  return this.select(function() {
    return this.insertBefore(n.apply(this, arguments), o.apply(this, arguments) || null);
  });
}
function mg() {
  var e = this.parentNode;
  e && e.removeChild(this);
}
function yg() {
  return this.each(mg);
}
function _g() {
  var e = this.cloneNode(!1), t = this.parentNode;
  return t ? t.insertBefore(e, this.nextSibling) : e;
}
function wg() {
  var e = this.cloneNode(!0), t = this.parentNode;
  return t ? t.insertBefore(e, this.nextSibling) : e;
}
function bg(e) {
  return this.select(e ? wg : _g);
}
function xg(e) {
  return arguments.length ? this.property("__data__", e) : this.node().__data__;
}
function Sg(e) {
  return function(t) {
    e.call(this, t, this.__data__);
  };
}
function Eg(e) {
  return e.trim().split(/^|\s+/).map(function(t) {
    var n = "", o = t.indexOf(".");
    return o >= 0 && (n = t.slice(o + 1), t = t.slice(0, o)), { type: t, name: n };
  });
}
function Cg(e) {
  return function() {
    var t = this.__on;
    if (t) {
      for (var n = 0, o = -1, i = t.length, r; n < i; ++n)
        r = t[n], (!e.type || r.type === e.type) && r.name === e.name ? this.removeEventListener(r.type, r.listener, r.options) : t[++o] = r;
      ++o ? t.length = o : delete this.__on;
    }
  };
}
function Ng(e, t, n) {
  return function() {
    var o = this.__on, i, r = Sg(t);
    if (o) {
      for (var s = 0, l = o.length; s < l; ++s)
        if ((i = o[s]).type === e.type && i.name === e.name) {
          this.removeEventListener(i.type, i.listener, i.options), this.addEventListener(i.type, i.listener = r, i.options = n), i.value = t;
          return;
        }
    }
    this.addEventListener(e.type, r, n), i = { type: e.type, name: e.name, value: t, listener: r, options: n }, o ? o.push(i) : this.__on = [i];
  };
}
function kg(e, t, n) {
  var o = Eg(e + ""), i, r = o.length, s;
  if (arguments.length < 2) {
    var l = this.node().__on;
    if (l) {
      for (var a = 0, u = l.length, c; a < u; ++a)
        for (i = 0, c = l[a]; i < r; ++i)
          if ((s = o[i]).type === c.type && s.name === c.name)
            return c.value;
    }
    return;
  }
  for (l = t ? Ng : Cg, i = 0; i < r; ++i)
    this.each(l(o[i], t, n));
  return this;
}
function Ju(e, t, n) {
  var o = Xu(e), i = o.CustomEvent;
  typeof i == "function" ? i = new i(t, n) : (i = o.document.createEvent("Event"), n ? (i.initEvent(t, n.bubbles, n.cancelable), i.detail = n.detail) : i.initEvent(t, !1, !1)), e.dispatchEvent(i);
}
function Tg(e, t) {
  return function() {
    return Ju(this, e, t);
  };
}
function Mg(e, t) {
  return function() {
    return Ju(this, e, t.apply(this, arguments));
  };
}
function Ig(e, t) {
  return this.each((typeof t == "function" ? Mg : Tg)(e, t));
}
function* $g() {
  for (var e = this._groups, t = 0, n = e.length; t < n; ++t)
    for (var o = e[t], i = 0, r = o.length, s; i < r; ++i)
      (s = o[i]) && (yield s);
}
var Qu = [null];
function wt(e, t) {
  this._groups = e, this._parents = t;
}
function Wo() {
  return new wt([[document.documentElement]], Qu);
}
function Pg() {
  return this;
}
wt.prototype = Wo.prototype = {
  constructor: wt,
  select: ip,
  selectAll: ap,
  selectChild: fp,
  selectChildren: vp,
  filter: mp,
  data: Sp,
  enter: yp,
  exit: Cp,
  join: Np,
  merge: kp,
  selection: Pg,
  order: Tp,
  sort: Mp,
  call: $p,
  nodes: Pp,
  node: Ap,
  size: Dp,
  empty: Op,
  each: Rp,
  attr: Up,
  style: Xp,
  property: qp,
  classed: tg,
  text: rg,
  html: ug,
  raise: dg,
  lower: hg,
  append: pg,
  insert: vg,
  remove: yg,
  clone: bg,
  datum: xg,
  on: kg,
  dispatch: Ig,
  [Symbol.iterator]: $g
};
function Et(e) {
  return typeof e == "string" ? new wt([[document.querySelector(e)]], [document.documentElement]) : new wt([[e]], Qu);
}
function Ag(e) {
  let t;
  for (; t = e.sourceEvent; )
    e = t;
  return e;
}
function Dt(e, t) {
  if (e = Ag(e), t === void 0 && (t = e.currentTarget), t) {
    var n = t.ownerSVGElement || t;
    if (n.createSVGPoint) {
      var o = n.createSVGPoint();
      return o.x = e.clientX, o.y = e.clientY, o = o.matrixTransform(t.getScreenCTM().inverse()), [o.x, o.y];
    }
    if (t.getBoundingClientRect) {
      var i = t.getBoundingClientRect();
      return [e.clientX - i.left - t.clientLeft, e.clientY - i.top - t.clientTop];
    }
  }
  return [e.pageX, e.pageY];
}
const Dg = { passive: !1 }, Do = { capture: !0, passive: !1 };
function Cr(e) {
  e.stopImmediatePropagation();
}
function Kn(e) {
  e.preventDefault(), e.stopImmediatePropagation();
}
function ec(e) {
  var t = e.document.documentElement, n = Et(e).on("dragstart.drag", Kn, Do);
  "onselectstart" in t ? n.on("selectstart.drag", Kn, Do) : (t.__noselect = t.style.MozUserSelect, t.style.MozUserSelect = "none");
}
function tc(e, t) {
  var n = e.document.documentElement, o = Et(e).on("dragstart.drag", null);
  t && (o.on("click.drag", Kn, Do), setTimeout(function() {
    o.on("click.drag", null);
  }, 0)), "onselectstart" in n ? o.on("selectstart.drag", null) : (n.style.MozUserSelect = n.__noselect, delete n.__noselect);
}
const ni = (e) => () => e;
function jr(e, {
  sourceEvent: t,
  subject: n,
  target: o,
  identifier: i,
  active: r,
  x: s,
  y: l,
  dx: a,
  dy: u,
  dispatch: c
}) {
  Object.defineProperties(this, {
    type: { value: e, enumerable: !0, configurable: !0 },
    sourceEvent: { value: t, enumerable: !0, configurable: !0 },
    subject: { value: n, enumerable: !0, configurable: !0 },
    target: { value: o, enumerable: !0, configurable: !0 },
    identifier: { value: i, enumerable: !0, configurable: !0 },
    active: { value: r, enumerable: !0, configurable: !0 },
    x: { value: s, enumerable: !0, configurable: !0 },
    y: { value: l, enumerable: !0, configurable: !0 },
    dx: { value: a, enumerable: !0, configurable: !0 },
    dy: { value: u, enumerable: !0, configurable: !0 },
    _: { value: c }
  });
}
jr.prototype.on = function() {
  var e = this._.on.apply(this._, arguments);
  return e === this._ ? this : e;
};
function Og(e) {
  return !e.ctrlKey && !e.button;
}
function Rg() {
  return this.parentNode;
}
function Vg(e, t) {
  return t ?? { x: e.x, y: e.y };
}
function Bg() {
  return navigator.maxTouchPoints || "ontouchstart" in this;
}
function zg() {
  var e = Og, t = Rg, n = Vg, o = Bg, i = {}, r = or("start", "drag", "end"), s = 0, l, a, u, c, d = 0;
  function v(N) {
    N.on("mousedown.drag", y).filter(o).on("touchstart.drag", I).on("touchmove.drag", $, Dg).on("touchend.drag touchcancel.drag", V).style("touch-action", "none").style("-webkit-tap-highlight-color", "rgba(0,0,0,0)");
  }
  function y(N, Y) {
    if (!(c || !e.call(this, N, Y))) {
      var Z = S(this, t.call(this, N, Y), N, Y, "mouse");
      Z && (Et(N.view).on("mousemove.drag", k, Do).on("mouseup.drag", C, Do), ec(N.view), Cr(N), u = !1, l = N.clientX, a = N.clientY, Z("start", N));
    }
  }
  function k(N) {
    if (Kn(N), !u) {
      var Y = N.clientX - l, Z = N.clientY - a;
      u = Y * Y + Z * Z > d;
    }
    i.mouse("drag", N);
  }
  function C(N) {
    Et(N.view).on("mousemove.drag mouseup.drag", null), tc(N.view, u), Kn(N), i.mouse("end", N);
  }
  function I(N, Y) {
    if (e.call(this, N, Y)) {
      var Z = N.changedTouches, q = t.call(this, N, Y), X = Z.length, oe, J;
      for (oe = 0; oe < X; ++oe)
        (J = S(this, q, N, Y, Z[oe].identifier, Z[oe])) && (Cr(N), J("start", N, Z[oe]));
    }
  }
  function $(N) {
    var Y = N.changedTouches, Z = Y.length, q, X;
    for (q = 0; q < Z; ++q)
      (X = i[Y[q].identifier]) && (Kn(N), X("drag", N, Y[q]));
  }
  function V(N) {
    var Y = N.changedTouches, Z = Y.length, q, X;
    for (c && clearTimeout(c), c = setTimeout(function() {
      c = null;
    }, 500), q = 0; q < Z; ++q)
      (X = i[Y[q].identifier]) && (Cr(N), X("end", N, Y[q]));
  }
  function S(N, Y, Z, q, X, oe) {
    var J = r.copy(), W = Dt(oe || Z, Y), P, ce, T;
    if ((T = n.call(N, new jr("beforestart", {
      sourceEvent: Z,
      target: v,
      identifier: X,
      active: s,
      x: W[0],
      y: W[1],
      dx: 0,
      dy: 0,
      dispatch: J
    }), q)) != null)
      return P = T.x - W[0] || 0, ce = T.y - W[1] || 0, function G(D, L, F) {
        var Q = W, ee;
        switch (D) {
          case "start":
            i[X] = G, ee = s++;
            break;
          case "end":
            delete i[X], --s;
          case "drag":
            W = Dt(F || L, Y), ee = s;
            break;
        }
        J.call(
          D,
          N,
          new jr(D, {
            sourceEvent: L,
            subject: T,
            target: v,
            identifier: X,
            active: ee,
            x: W[0] + P,
            y: W[1] + ce,
            dx: W[0] - Q[0],
            dy: W[1] - Q[1],
            dispatch: J
          }),
          q
        );
      };
  }
  return v.filter = function(N) {
    return arguments.length ? (e = typeof N == "function" ? N : ni(!!N), v) : e;
  }, v.container = function(N) {
    return arguments.length ? (t = typeof N == "function" ? N : ni(N), v) : t;
  }, v.subject = function(N) {
    return arguments.length ? (n = typeof N == "function" ? N : ni(N), v) : n;
  }, v.touchable = function(N) {
    return arguments.length ? (o = typeof N == "function" ? N : ni(!!N), v) : o;
  }, v.on = function() {
    var N = r.on.apply(r, arguments);
    return N === r ? v : N;
  }, v.clickDistance = function(N) {
    return arguments.length ? (d = (N = +N) * N, v) : Math.sqrt(d);
  }, v;
}
function Ts(e, t, n) {
  e.prototype = t.prototype = n, n.constructor = e;
}
function nc(e, t) {
  var n = Object.create(e.prototype);
  for (var o in t)
    n[o] = t[o];
  return n;
}
function Xo() {
}
var Oo = 0.7, Di = 1 / Oo, jn = "\\s*([+-]?\\d+)\\s*", Ro = "\\s*([+-]?(?:\\d*\\.)?\\d+(?:[eE][+-]?\\d+)?)\\s*", Ht = "\\s*([+-]?(?:\\d*\\.)?\\d+(?:[eE][+-]?\\d+)?)%\\s*", Hg = /^#([0-9a-f]{3,8})$/, Lg = new RegExp(`^rgb\\(${jn},${jn},${jn}\\)$`), Fg = new RegExp(`^rgb\\(${Ht},${Ht},${Ht}\\)$`), Ug = new RegExp(`^rgba\\(${jn},${jn},${jn},${Ro}\\)$`), Gg = new RegExp(`^rgba\\(${Ht},${Ht},${Ht},${Ro}\\)$`), Yg = new RegExp(`^hsl\\(${Ro},${Ht},${Ht}\\)$`), Wg = new RegExp(`^hsla\\(${Ro},${Ht},${Ht},${Ro}\\)$`), Rl = {
  aliceblue: 15792383,
  antiquewhite: 16444375,
  aqua: 65535,
  aquamarine: 8388564,
  azure: 15794175,
  beige: 16119260,
  bisque: 16770244,
  black: 0,
  blanchedalmond: 16772045,
  blue: 255,
  blueviolet: 9055202,
  brown: 10824234,
  burlywood: 14596231,
  cadetblue: 6266528,
  chartreuse: 8388352,
  chocolate: 13789470,
  coral: 16744272,
  cornflowerblue: 6591981,
  cornsilk: 16775388,
  crimson: 14423100,
  cyan: 65535,
  darkblue: 139,
  darkcyan: 35723,
  darkgoldenrod: 12092939,
  darkgray: 11119017,
  darkgreen: 25600,
  darkgrey: 11119017,
  darkkhaki: 12433259,
  darkmagenta: 9109643,
  darkolivegreen: 5597999,
  darkorange: 16747520,
  darkorchid: 10040012,
  darkred: 9109504,
  darksalmon: 15308410,
  darkseagreen: 9419919,
  darkslateblue: 4734347,
  darkslategray: 3100495,
  darkslategrey: 3100495,
  darkturquoise: 52945,
  darkviolet: 9699539,
  deeppink: 16716947,
  deepskyblue: 49151,
  dimgray: 6908265,
  dimgrey: 6908265,
  dodgerblue: 2003199,
  firebrick: 11674146,
  floralwhite: 16775920,
  forestgreen: 2263842,
  fuchsia: 16711935,
  gainsboro: 14474460,
  ghostwhite: 16316671,
  gold: 16766720,
  goldenrod: 14329120,
  gray: 8421504,
  green: 32768,
  greenyellow: 11403055,
  grey: 8421504,
  honeydew: 15794160,
  hotpink: 16738740,
  indianred: 13458524,
  indigo: 4915330,
  ivory: 16777200,
  khaki: 15787660,
  lavender: 15132410,
  lavenderblush: 16773365,
  lawngreen: 8190976,
  lemonchiffon: 16775885,
  lightblue: 11393254,
  lightcoral: 15761536,
  lightcyan: 14745599,
  lightgoldenrodyellow: 16448210,
  lightgray: 13882323,
  lightgreen: 9498256,
  lightgrey: 13882323,
  lightpink: 16758465,
  lightsalmon: 16752762,
  lightseagreen: 2142890,
  lightskyblue: 8900346,
  lightslategray: 7833753,
  lightslategrey: 7833753,
  lightsteelblue: 11584734,
  lightyellow: 16777184,
  lime: 65280,
  limegreen: 3329330,
  linen: 16445670,
  magenta: 16711935,
  maroon: 8388608,
  mediumaquamarine: 6737322,
  mediumblue: 205,
  mediumorchid: 12211667,
  mediumpurple: 9662683,
  mediumseagreen: 3978097,
  mediumslateblue: 8087790,
  mediumspringgreen: 64154,
  mediumturquoise: 4772300,
  mediumvioletred: 13047173,
  midnightblue: 1644912,
  mintcream: 16121850,
  mistyrose: 16770273,
  moccasin: 16770229,
  navajowhite: 16768685,
  navy: 128,
  oldlace: 16643558,
  olive: 8421376,
  olivedrab: 7048739,
  orange: 16753920,
  orangered: 16729344,
  orchid: 14315734,
  palegoldenrod: 15657130,
  palegreen: 10025880,
  paleturquoise: 11529966,
  palevioletred: 14381203,
  papayawhip: 16773077,
  peachpuff: 16767673,
  peru: 13468991,
  pink: 16761035,
  plum: 14524637,
  powderblue: 11591910,
  purple: 8388736,
  rebeccapurple: 6697881,
  red: 16711680,
  rosybrown: 12357519,
  royalblue: 4286945,
  saddlebrown: 9127187,
  salmon: 16416882,
  sandybrown: 16032864,
  seagreen: 3050327,
  seashell: 16774638,
  sienna: 10506797,
  silver: 12632256,
  skyblue: 8900331,
  slateblue: 6970061,
  slategray: 7372944,
  slategrey: 7372944,
  snow: 16775930,
  springgreen: 65407,
  steelblue: 4620980,
  tan: 13808780,
  teal: 32896,
  thistle: 14204888,
  tomato: 16737095,
  turquoise: 4251856,
  violet: 15631086,
  wheat: 16113331,
  white: 16777215,
  whitesmoke: 16119285,
  yellow: 16776960,
  yellowgreen: 10145074
};
Ts(Xo, Pn, {
  copy(e) {
    return Object.assign(new this.constructor(), this, e);
  },
  displayable() {
    return this.rgb().displayable();
  },
  hex: Vl,
  // Deprecated! Use color.formatHex.
  formatHex: Vl,
  formatHex8: Xg,
  formatHsl: Kg,
  formatRgb: Bl,
  toString: Bl
});
function Vl() {
  return this.rgb().formatHex();
}
function Xg() {
  return this.rgb().formatHex8();
}
function Kg() {
  return oc(this).formatHsl();
}
function Bl() {
  return this.rgb().formatRgb();
}
function Pn(e) {
  var t, n;
  return e = (e + "").trim().toLowerCase(), (t = Hg.exec(e)) ? (n = t[1].length, t = parseInt(t[1], 16), n === 6 ? zl(t) : n === 3 ? new mt(t >> 8 & 15 | t >> 4 & 240, t >> 4 & 15 | t & 240, (t & 15) << 4 | t & 15, 1) : n === 8 ? oi(t >> 24 & 255, t >> 16 & 255, t >> 8 & 255, (t & 255) / 255) : n === 4 ? oi(t >> 12 & 15 | t >> 8 & 240, t >> 8 & 15 | t >> 4 & 240, t >> 4 & 15 | t & 240, ((t & 15) << 4 | t & 15) / 255) : null) : (t = Lg.exec(e)) ? new mt(t[1], t[2], t[3], 1) : (t = Fg.exec(e)) ? new mt(t[1] * 255 / 100, t[2] * 255 / 100, t[3] * 255 / 100, 1) : (t = Ug.exec(e)) ? oi(t[1], t[2], t[3], t[4]) : (t = Gg.exec(e)) ? oi(t[1] * 255 / 100, t[2] * 255 / 100, t[3] * 255 / 100, t[4]) : (t = Yg.exec(e)) ? Fl(t[1], t[2] / 100, t[3] / 100, 1) : (t = Wg.exec(e)) ? Fl(t[1], t[2] / 100, t[3] / 100, t[4]) : Rl.hasOwnProperty(e) ? zl(Rl[e]) : e === "transparent" ? new mt(NaN, NaN, NaN, 0) : null;
}
function zl(e) {
  return new mt(e >> 16 & 255, e >> 8 & 255, e & 255, 1);
}
function oi(e, t, n, o) {
  return o <= 0 && (e = t = n = NaN), new mt(e, t, n, o);
}
function jg(e) {
  return e instanceof Xo || (e = Pn(e)), e ? (e = e.rgb(), new mt(e.r, e.g, e.b, e.opacity)) : new mt();
}
function Zr(e, t, n, o) {
  return arguments.length === 1 ? jg(e) : new mt(e, t, n, o ?? 1);
}
function mt(e, t, n, o) {
  this.r = +e, this.g = +t, this.b = +n, this.opacity = +o;
}
Ts(mt, Zr, nc(Xo, {
  brighter(e) {
    return e = e == null ? Di : Math.pow(Di, e), new mt(this.r * e, this.g * e, this.b * e, this.opacity);
  },
  darker(e) {
    return e = e == null ? Oo : Math.pow(Oo, e), new mt(this.r * e, this.g * e, this.b * e, this.opacity);
  },
  rgb() {
    return this;
  },
  clamp() {
    return new mt(Mn(this.r), Mn(this.g), Mn(this.b), Oi(this.opacity));
  },
  displayable() {
    return -0.5 <= this.r && this.r < 255.5 && -0.5 <= this.g && this.g < 255.5 && -0.5 <= this.b && this.b < 255.5 && 0 <= this.opacity && this.opacity <= 1;
  },
  hex: Hl,
  // Deprecated! Use color.formatHex.
  formatHex: Hl,
  formatHex8: Zg,
  formatRgb: Ll,
  toString: Ll
}));
function Hl() {
  return `#${kn(this.r)}${kn(this.g)}${kn(this.b)}`;
}
function Zg() {
  return `#${kn(this.r)}${kn(this.g)}${kn(this.b)}${kn((isNaN(this.opacity) ? 1 : this.opacity) * 255)}`;
}
function Ll() {
  const e = Oi(this.opacity);
  return `${e === 1 ? "rgb(" : "rgba("}${Mn(this.r)}, ${Mn(this.g)}, ${Mn(this.b)}${e === 1 ? ")" : `, ${e})`}`;
}
function Oi(e) {
  return isNaN(e) ? 1 : Math.max(0, Math.min(1, e));
}
function Mn(e) {
  return Math.max(0, Math.min(255, Math.round(e) || 0));
}
function kn(e) {
  return e = Mn(e), (e < 16 ? "0" : "") + e.toString(16);
}
function Fl(e, t, n, o) {
  return o <= 0 ? e = t = n = NaN : n <= 0 || n >= 1 ? e = t = NaN : t <= 0 && (e = NaN), new Ct(e, t, n, o);
}
function oc(e) {
  if (e instanceof Ct)
    return new Ct(e.h, e.s, e.l, e.opacity);
  if (e instanceof Xo || (e = Pn(e)), !e)
    return new Ct();
  if (e instanceof Ct)
    return e;
  e = e.rgb();
  var t = e.r / 255, n = e.g / 255, o = e.b / 255, i = Math.min(t, n, o), r = Math.max(t, n, o), s = NaN, l = r - i, a = (r + i) / 2;
  return l ? (t === r ? s = (n - o) / l + (n < o) * 6 : n === r ? s = (o - t) / l + 2 : s = (t - n) / l + 4, l /= a < 0.5 ? r + i : 2 - r - i, s *= 60) : l = a > 0 && a < 1 ? 0 : s, new Ct(s, l, a, e.opacity);
}
function qg(e, t, n, o) {
  return arguments.length === 1 ? oc(e) : new Ct(e, t, n, o ?? 1);
}
function Ct(e, t, n, o) {
  this.h = +e, this.s = +t, this.l = +n, this.opacity = +o;
}
Ts(Ct, qg, nc(Xo, {
  brighter(e) {
    return e = e == null ? Di : Math.pow(Di, e), new Ct(this.h, this.s, this.l * e, this.opacity);
  },
  darker(e) {
    return e = e == null ? Oo : Math.pow(Oo, e), new Ct(this.h, this.s, this.l * e, this.opacity);
  },
  rgb() {
    var e = this.h % 360 + (this.h < 0) * 360, t = isNaN(e) || isNaN(this.s) ? 0 : this.s, n = this.l, o = n + (n < 0.5 ? n : 1 - n) * t, i = 2 * n - o;
    return new mt(
      Nr(e >= 240 ? e - 240 : e + 120, i, o),
      Nr(e, i, o),
      Nr(e < 120 ? e + 240 : e - 120, i, o),
      this.opacity
    );
  },
  clamp() {
    return new Ct(Ul(this.h), ii(this.s), ii(this.l), Oi(this.opacity));
  },
  displayable() {
    return (0 <= this.s && this.s <= 1 || isNaN(this.s)) && 0 <= this.l && this.l <= 1 && 0 <= this.opacity && this.opacity <= 1;
  },
  formatHsl() {
    const e = Oi(this.opacity);
    return `${e === 1 ? "hsl(" : "hsla("}${Ul(this.h)}, ${ii(this.s) * 100}%, ${ii(this.l) * 100}%${e === 1 ? ")" : `, ${e})`}`;
  }
}));
function Ul(e) {
  return e = (e || 0) % 360, e < 0 ? e + 360 : e;
}
function ii(e) {
  return Math.max(0, Math.min(1, e || 0));
}
function Nr(e, t, n) {
  return (e < 60 ? t + (n - t) * e / 60 : e < 180 ? n : e < 240 ? t + (n - t) * (240 - e) / 60 : t) * 255;
}
const Ms = (e) => () => e;
function Jg(e, t) {
  return function(n) {
    return e + n * t;
  };
}
function Qg(e, t, n) {
  return e = Math.pow(e, n), t = Math.pow(t, n) - e, n = 1 / n, function(o) {
    return Math.pow(e + o * t, n);
  };
}
function ev(e) {
  return (e = +e) == 1 ? ic : function(t, n) {
    return n - t ? Qg(t, n, e) : Ms(isNaN(t) ? n : t);
  };
}
function ic(e, t) {
  var n = t - e;
  return n ? Jg(e, n) : Ms(isNaN(e) ? t : e);
}
const Ri = (function e(t) {
  var n = ev(t);
  function o(i, r) {
    var s = n((i = Zr(i)).r, (r = Zr(r)).r), l = n(i.g, r.g), a = n(i.b, r.b), u = ic(i.opacity, r.opacity);
    return function(c) {
      return i.r = s(c), i.g = l(c), i.b = a(c), i.opacity = u(c), i + "";
    };
  }
  return o.gamma = e, o;
})(1);
function tv(e, t) {
  t || (t = []);
  var n = e ? Math.min(t.length, e.length) : 0, o = t.slice(), i;
  return function(r) {
    for (i = 0; i < n; ++i)
      o[i] = e[i] * (1 - r) + t[i] * r;
    return o;
  };
}
function nv(e) {
  return ArrayBuffer.isView(e) && !(e instanceof DataView);
}
function ov(e, t) {
  var n = t ? t.length : 0, o = e ? Math.min(n, e.length) : 0, i = new Array(o), r = new Array(n), s;
  for (s = 0; s < o; ++s)
    i[s] = Eo(e[s], t[s]);
  for (; s < n; ++s)
    r[s] = t[s];
  return function(l) {
    for (s = 0; s < o; ++s)
      r[s] = i[s](l);
    return r;
  };
}
function iv(e, t) {
  var n = /* @__PURE__ */ new Date();
  return e = +e, t = +t, function(o) {
    return n.setTime(e * (1 - o) + t * o), n;
  };
}
function Rt(e, t) {
  return e = +e, t = +t, function(n) {
    return e * (1 - n) + t * n;
  };
}
function rv(e, t) {
  var n = {}, o = {}, i;
  (e === null || typeof e != "object") && (e = {}), (t === null || typeof t != "object") && (t = {});
  for (i in t)
    i in e ? n[i] = Eo(e[i], t[i]) : o[i] = t[i];
  return function(r) {
    for (i in n)
      o[i] = n[i](r);
    return o;
  };
}
var qr = /[-+]?(?:\d+\.?\d*|\.?\d+)(?:[eE][-+]?\d+)?/g, kr = new RegExp(qr.source, "g");
function sv(e) {
  return function() {
    return e;
  };
}
function lv(e) {
  return function(t) {
    return e(t) + "";
  };
}
function rc(e, t) {
  var n = qr.lastIndex = kr.lastIndex = 0, o, i, r, s = -1, l = [], a = [];
  for (e = e + "", t = t + ""; (o = qr.exec(e)) && (i = kr.exec(t)); )
    (r = i.index) > n && (r = t.slice(n, r), l[s] ? l[s] += r : l[++s] = r), (o = o[0]) === (i = i[0]) ? l[s] ? l[s] += i : l[++s] = i : (l[++s] = null, a.push({ i: s, x: Rt(o, i) })), n = kr.lastIndex;
  return n < t.length && (r = t.slice(n), l[s] ? l[s] += r : l[++s] = r), l.length < 2 ? a[0] ? lv(a[0].x) : sv(t) : (t = a.length, function(u) {
    for (var c = 0, d; c < t; ++c)
      l[(d = a[c]).i] = d.x(u);
    return l.join("");
  });
}
function Eo(e, t) {
  var n = typeof t, o;
  return t == null || n === "boolean" ? Ms(t) : (n === "number" ? Rt : n === "string" ? (o = Pn(t)) ? (t = o, Ri) : rc : t instanceof Pn ? Ri : t instanceof Date ? iv : nv(t) ? tv : Array.isArray(t) ? ov : typeof t.valueOf != "function" && typeof t.toString != "function" || isNaN(t) ? rv : Rt)(e, t);
}
var Gl = 180 / Math.PI, Jr = {
  translateX: 0,
  translateY: 0,
  rotate: 0,
  skewX: 0,
  scaleX: 1,
  scaleY: 1
};
function sc(e, t, n, o, i, r) {
  var s, l, a;
  return (s = Math.sqrt(e * e + t * t)) && (e /= s, t /= s), (a = e * n + t * o) && (n -= e * a, o -= t * a), (l = Math.sqrt(n * n + o * o)) && (n /= l, o /= l, a /= l), e * o < t * n && (e = -e, t = -t, a = -a, s = -s), {
    translateX: i,
    translateY: r,
    rotate: Math.atan2(t, e) * Gl,
    skewX: Math.atan(a) * Gl,
    scaleX: s,
    scaleY: l
  };
}
var ri;
function av(e) {
  const t = new (typeof DOMMatrix == "function" ? DOMMatrix : WebKitCSSMatrix)(e + "");
  return t.isIdentity ? Jr : sc(t.a, t.b, t.c, t.d, t.e, t.f);
}
function uv(e) {
  return e == null || (ri || (ri = document.createElementNS("http://www.w3.org/2000/svg", "g")), ri.setAttribute("transform", e), !(e = ri.transform.baseVal.consolidate())) ? Jr : (e = e.matrix, sc(e.a, e.b, e.c, e.d, e.e, e.f));
}
function lc(e, t, n, o) {
  function i(u) {
    return u.length ? u.pop() + " " : "";
  }
  function r(u, c, d, v, y, k) {
    if (u !== d || c !== v) {
      var C = y.push("translate(", null, t, null, n);
      k.push({ i: C - 4, x: Rt(u, d) }, { i: C - 2, x: Rt(c, v) });
    } else (d || v) && y.push("translate(" + d + t + v + n);
  }
  function s(u, c, d, v) {
    u !== c ? (u - c > 180 ? c += 360 : c - u > 180 && (u += 360), v.push({ i: d.push(i(d) + "rotate(", null, o) - 2, x: Rt(u, c) })) : c && d.push(i(d) + "rotate(" + c + o);
  }
  function l(u, c, d, v) {
    u !== c ? v.push({ i: d.push(i(d) + "skewX(", null, o) - 2, x: Rt(u, c) }) : c && d.push(i(d) + "skewX(" + c + o);
  }
  function a(u, c, d, v, y, k) {
    if (u !== d || c !== v) {
      var C = y.push(i(y) + "scale(", null, ",", null, ")");
      k.push({ i: C - 4, x: Rt(u, d) }, { i: C - 2, x: Rt(c, v) });
    } else (d !== 1 || v !== 1) && y.push(i(y) + "scale(" + d + "," + v + ")");
  }
  return function(u, c) {
    var d = [], v = [];
    return u = e(u), c = e(c), r(u.translateX, u.translateY, c.translateX, c.translateY, d, v), s(u.rotate, c.rotate, d, v), l(u.skewX, c.skewX, d, v), a(u.scaleX, u.scaleY, c.scaleX, c.scaleY, d, v), u = c = null, function(y) {
      for (var k = -1, C = v.length, I; ++k < C; )
        d[(I = v[k]).i] = I.x(y);
      return d.join("");
    };
  };
}
var cv = lc(av, "px, ", "px)", "deg)"), dv = lc(uv, ", ", ")", ")"), fv = 1e-12;
function Yl(e) {
  return ((e = Math.exp(e)) + 1 / e) / 2;
}
function hv(e) {
  return ((e = Math.exp(e)) - 1 / e) / 2;
}
function pv(e) {
  return ((e = Math.exp(2 * e)) - 1) / (e + 1);
}
const _i = (function e(t, n, o) {
  function i(r, s) {
    var l = r[0], a = r[1], u = r[2], c = s[0], d = s[1], v = s[2], y = c - l, k = d - a, C = y * y + k * k, I, $;
    if (C < fv)
      $ = Math.log(v / u) / t, I = function(q) {
        return [
          l + q * y,
          a + q * k,
          u * Math.exp(t * q * $)
        ];
      };
    else {
      var V = Math.sqrt(C), S = (v * v - u * u + o * C) / (2 * u * n * V), N = (v * v - u * u - o * C) / (2 * v * n * V), Y = Math.log(Math.sqrt(S * S + 1) - S), Z = Math.log(Math.sqrt(N * N + 1) - N);
      $ = (Z - Y) / t, I = function(q) {
        var X = q * $, oe = Yl(Y), J = u / (n * V) * (oe * pv(t * X + Y) - hv(Y));
        return [
          l + J * y,
          a + J * k,
          u * oe / Yl(t * X + Y)
        ];
      };
    }
    return I.duration = $ * 1e3 * t / Math.SQRT2, I;
  }
  return i.rho = function(r) {
    var s = Math.max(1e-3, +r), l = s * s, a = l * l;
    return e(s, l, a);
  }, i;
})(Math.SQRT2, 2, 4);
var to = 0, ho = 0, uo = 0, ac = 1e3, Vi, po, Bi = 0, An = 0, rr = 0, Vo = typeof performance == "object" && performance.now ? performance : Date, uc = typeof window == "object" && window.requestAnimationFrame ? window.requestAnimationFrame.bind(window) : function(e) {
  setTimeout(e, 17);
};
function Is() {
  return An || (uc(gv), An = Vo.now() + rr);
}
function gv() {
  An = 0;
}
function zi() {
  this._call = this._time = this._next = null;
}
zi.prototype = cc.prototype = {
  constructor: zi,
  restart: function(e, t, n) {
    if (typeof e != "function")
      throw new TypeError("callback is not a function");
    n = (n == null ? Is() : +n) + (t == null ? 0 : +t), !this._next && po !== this && (po ? po._next = this : Vi = this, po = this), this._call = e, this._time = n, Qr();
  },
  stop: function() {
    this._call && (this._call = null, this._time = 1 / 0, Qr());
  }
};
function cc(e, t, n) {
  var o = new zi();
  return o.restart(e, t, n), o;
}
function vv() {
  Is(), ++to;
  for (var e = Vi, t; e; )
    (t = An - e._time) >= 0 && e._call.call(void 0, t), e = e._next;
  --to;
}
function Wl() {
  An = (Bi = Vo.now()) + rr, to = ho = 0;
  try {
    vv();
  } finally {
    to = 0, yv(), An = 0;
  }
}
function mv() {
  var e = Vo.now(), t = e - Bi;
  t > ac && (rr -= t, Bi = e);
}
function yv() {
  for (var e, t = Vi, n, o = 1 / 0; t; )
    t._call ? (o > t._time && (o = t._time), e = t, t = t._next) : (n = t._next, t._next = null, t = e ? e._next = n : Vi = n);
  po = e, Qr(o);
}
function Qr(e) {
  if (!to) {
    ho && (ho = clearTimeout(ho));
    var t = e - An;
    t > 24 ? (e < 1 / 0 && (ho = setTimeout(Wl, e - Vo.now() - rr)), uo && (uo = clearInterval(uo))) : (uo || (Bi = Vo.now(), uo = setInterval(mv, ac)), to = 1, uc(Wl));
  }
}
function Xl(e, t, n) {
  var o = new zi();
  return t = t == null ? 0 : +t, o.restart((i) => {
    o.stop(), e(i + t);
  }, t, n), o;
}
var _v = or("start", "end", "cancel", "interrupt"), wv = [], dc = 0, Kl = 1, es = 2, wi = 3, jl = 4, ts = 5, bi = 6;
function sr(e, t, n, o, i, r) {
  var s = e.__transition;
  if (!s)
    e.__transition = {};
  else if (n in s)
    return;
  bv(e, n, {
    name: t,
    index: o,
    // For context during callback.
    group: i,
    // For context during callback.
    on: _v,
    tween: wv,
    time: r.time,
    delay: r.delay,
    duration: r.duration,
    ease: r.ease,
    timer: null,
    state: dc
  });
}
function $s(e, t) {
  var n = Tt(e, t);
  if (n.state > dc)
    throw new Error("too late; already scheduled");
  return n;
}
function Ut(e, t) {
  var n = Tt(e, t);
  if (n.state > wi)
    throw new Error("too late; already running");
  return n;
}
function Tt(e, t) {
  var n = e.__transition;
  if (!n || !(n = n[t]))
    throw new Error("transition not found");
  return n;
}
function bv(e, t, n) {
  var o = e.__transition, i;
  o[t] = n, n.timer = cc(r, 0, n.time);
  function r(u) {
    n.state = Kl, n.timer.restart(s, n.delay, n.time), n.delay <= u && s(u - n.delay);
  }
  function s(u) {
    var c, d, v, y;
    if (n.state !== Kl)
      return a();
    for (c in o)
      if (y = o[c], y.name === n.name) {
        if (y.state === wi)
          return Xl(s);
        y.state === jl ? (y.state = bi, y.timer.stop(), y.on.call("interrupt", e, e.__data__, y.index, y.group), delete o[c]) : +c < t && (y.state = bi, y.timer.stop(), y.on.call("cancel", e, e.__data__, y.index, y.group), delete o[c]);
      }
    if (Xl(function() {
      n.state === wi && (n.state = jl, n.timer.restart(l, n.delay, n.time), l(u));
    }), n.state = es, n.on.call("start", e, e.__data__, n.index, n.group), n.state === es) {
      for (n.state = wi, i = new Array(v = n.tween.length), c = 0, d = -1; c < v; ++c)
        (y = n.tween[c].value.call(e, e.__data__, n.index, n.group)) && (i[++d] = y);
      i.length = d + 1;
    }
  }
  function l(u) {
    for (var c = u < n.duration ? n.ease.call(null, u / n.duration) : (n.timer.restart(a), n.state = ts, 1), d = -1, v = i.length; ++d < v; )
      i[d].call(e, c);
    n.state === ts && (n.on.call("end", e, e.__data__, n.index, n.group), a());
  }
  function a() {
    n.state = bi, n.timer.stop(), delete o[t];
    for (var u in o)
      return;
    delete e.__transition;
  }
}
function xi(e, t) {
  var n = e.__transition, o, i, r = !0, s;
  if (n) {
    t = t == null ? null : t + "";
    for (s in n) {
      if ((o = n[s]).name !== t) {
        r = !1;
        continue;
      }
      i = o.state > es && o.state < ts, o.state = bi, o.timer.stop(), o.on.call(i ? "interrupt" : "cancel", e, e.__data__, o.index, o.group), delete n[s];
    }
    r && delete e.__transition;
  }
}
function xv(e) {
  return this.each(function() {
    xi(this, e);
  });
}
function Sv(e, t) {
  var n, o;
  return function() {
    var i = Ut(this, e), r = i.tween;
    if (r !== n) {
      o = n = r;
      for (var s = 0, l = o.length; s < l; ++s)
        if (o[s].name === t) {
          o = o.slice(), o.splice(s, 1);
          break;
        }
    }
    i.tween = o;
  };
}
function Ev(e, t, n) {
  var o, i;
  if (typeof n != "function")
    throw new Error();
  return function() {
    var r = Ut(this, e), s = r.tween;
    if (s !== o) {
      i = (o = s).slice();
      for (var l = { name: t, value: n }, a = 0, u = i.length; a < u; ++a)
        if (i[a].name === t) {
          i[a] = l;
          break;
        }
      a === u && i.push(l);
    }
    r.tween = i;
  };
}
function Cv(e, t) {
  var n = this._id;
  if (e += "", arguments.length < 2) {
    for (var o = Tt(this.node(), n).tween, i = 0, r = o.length, s; i < r; ++i)
      if ((s = o[i]).name === e)
        return s.value;
    return null;
  }
  return this.each((t == null ? Sv : Ev)(n, e, t));
}
function Ps(e, t, n) {
  var o = e._id;
  return e.each(function() {
    var i = Ut(this, o);
    (i.value || (i.value = {}))[t] = n.apply(this, arguments);
  }), function(i) {
    return Tt(i, o).value[t];
  };
}
function fc(e, t) {
  var n;
  return (typeof t == "number" ? Rt : t instanceof Pn ? Ri : (n = Pn(t)) ? (t = n, Ri) : rc)(e, t);
}
function Nv(e) {
  return function() {
    this.removeAttribute(e);
  };
}
function kv(e) {
  return function() {
    this.removeAttributeNS(e.space, e.local);
  };
}
function Tv(e, t, n) {
  var o, i = n + "", r;
  return function() {
    var s = this.getAttribute(e);
    return s === i ? null : s === o ? r : r = t(o = s, n);
  };
}
function Mv(e, t, n) {
  var o, i = n + "", r;
  return function() {
    var s = this.getAttributeNS(e.space, e.local);
    return s === i ? null : s === o ? r : r = t(o = s, n);
  };
}
function Iv(e, t, n) {
  var o, i, r;
  return function() {
    var s, l = n(this), a;
    return l == null ? void this.removeAttribute(e) : (s = this.getAttribute(e), a = l + "", s === a ? null : s === o && a === i ? r : (i = a, r = t(o = s, l)));
  };
}
function $v(e, t, n) {
  var o, i, r;
  return function() {
    var s, l = n(this), a;
    return l == null ? void this.removeAttributeNS(e.space, e.local) : (s = this.getAttributeNS(e.space, e.local), a = l + "", s === a ? null : s === o && a === i ? r : (i = a, r = t(o = s, l)));
  };
}
function Pv(e, t) {
  var n = ir(e), o = n === "transform" ? dv : fc;
  return this.attrTween(e, typeof t == "function" ? (n.local ? $v : Iv)(n, o, Ps(this, "attr." + e, t)) : t == null ? (n.local ? kv : Nv)(n) : (n.local ? Mv : Tv)(n, o, t));
}
function Av(e, t) {
  return function(n) {
    this.setAttribute(e, t.call(this, n));
  };
}
function Dv(e, t) {
  return function(n) {
    this.setAttributeNS(e.space, e.local, t.call(this, n));
  };
}
function Ov(e, t) {
  var n, o;
  function i() {
    var r = t.apply(this, arguments);
    return r !== o && (n = (o = r) && Dv(e, r)), n;
  }
  return i._value = t, i;
}
function Rv(e, t) {
  var n, o;
  function i() {
    var r = t.apply(this, arguments);
    return r !== o && (n = (o = r) && Av(e, r)), n;
  }
  return i._value = t, i;
}
function Vv(e, t) {
  var n = "attr." + e;
  if (arguments.length < 2)
    return (n = this.tween(n)) && n._value;
  if (t == null)
    return this.tween(n, null);
  if (typeof t != "function")
    throw new Error();
  var o = ir(e);
  return this.tween(n, (o.local ? Ov : Rv)(o, t));
}
function Bv(e, t) {
  return function() {
    $s(this, e).delay = +t.apply(this, arguments);
  };
}
function zv(e, t) {
  return t = +t, function() {
    $s(this, e).delay = t;
  };
}
function Hv(e) {
  var t = this._id;
  return arguments.length ? this.each((typeof e == "function" ? Bv : zv)(t, e)) : Tt(this.node(), t).delay;
}
function Lv(e, t) {
  return function() {
    Ut(this, e).duration = +t.apply(this, arguments);
  };
}
function Fv(e, t) {
  return t = +t, function() {
    Ut(this, e).duration = t;
  };
}
function Uv(e) {
  var t = this._id;
  return arguments.length ? this.each((typeof e == "function" ? Lv : Fv)(t, e)) : Tt(this.node(), t).duration;
}
function Gv(e, t) {
  if (typeof t != "function")
    throw new Error();
  return function() {
    Ut(this, e).ease = t;
  };
}
function Yv(e) {
  var t = this._id;
  return arguments.length ? this.each(Gv(t, e)) : Tt(this.node(), t).ease;
}
function Wv(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    if (typeof n != "function")
      throw new Error();
    Ut(this, e).ease = n;
  };
}
function Xv(e) {
  if (typeof e != "function")
    throw new Error();
  return this.each(Wv(this._id, e));
}
function Kv(e) {
  typeof e != "function" && (e = Gu(e));
  for (var t = this._groups, n = t.length, o = new Array(n), i = 0; i < n; ++i)
    for (var r = t[i], s = r.length, l = o[i] = [], a, u = 0; u < s; ++u)
      (a = r[u]) && e.call(a, a.__data__, u, r) && l.push(a);
  return new sn(o, this._parents, this._name, this._id);
}
function jv(e) {
  if (e._id !== this._id)
    throw new Error();
  for (var t = this._groups, n = e._groups, o = t.length, i = n.length, r = Math.min(o, i), s = new Array(o), l = 0; l < r; ++l)
    for (var a = t[l], u = n[l], c = a.length, d = s[l] = new Array(c), v, y = 0; y < c; ++y)
      (v = a[y] || u[y]) && (d[y] = v);
  for (; l < o; ++l)
    s[l] = t[l];
  return new sn(s, this._parents, this._name, this._id);
}
function Zv(e) {
  return (e + "").trim().split(/^|\s+/).every(function(t) {
    var n = t.indexOf(".");
    return n >= 0 && (t = t.slice(0, n)), !t || t === "start";
  });
}
function qv(e, t, n) {
  var o, i, r = Zv(t) ? $s : Ut;
  return function() {
    var s = r(this, e), l = s.on;
    l !== o && (i = (o = l).copy()).on(t, n), s.on = i;
  };
}
function Jv(e, t) {
  var n = this._id;
  return arguments.length < 2 ? Tt(this.node(), n).on.on(e) : this.each(qv(n, e, t));
}
function Qv(e) {
  return function() {
    var t = this.parentNode;
    for (var n in this.__transition)
      if (+n !== e)
        return;
    t && t.removeChild(this);
  };
}
function em() {
  return this.on("end.remove", Qv(this._id));
}
function tm(e) {
  var t = this._name, n = this._id;
  typeof e != "function" && (e = Ns(e));
  for (var o = this._groups, i = o.length, r = new Array(i), s = 0; s < i; ++s)
    for (var l = o[s], a = l.length, u = r[s] = new Array(a), c, d, v = 0; v < a; ++v)
      (c = l[v]) && (d = e.call(c, c.__data__, v, l)) && ("__data__" in c && (d.__data__ = c.__data__), u[v] = d, sr(u[v], t, n, v, u, Tt(c, n)));
  return new sn(r, this._parents, t, n);
}
function nm(e) {
  var t = this._name, n = this._id;
  typeof e != "function" && (e = Uu(e));
  for (var o = this._groups, i = o.length, r = [], s = [], l = 0; l < i; ++l)
    for (var a = o[l], u = a.length, c, d = 0; d < u; ++d)
      if (c = a[d]) {
        for (var v = e.call(c, c.__data__, d, a), y, k = Tt(c, n), C = 0, I = v.length; C < I; ++C)
          (y = v[C]) && sr(y, t, n, C, v, k);
        r.push(v), s.push(c);
      }
  return new sn(r, s, t, n);
}
var om = Wo.prototype.constructor;
function im() {
  return new om(this._groups, this._parents);
}
function rm(e, t) {
  var n, o, i;
  return function() {
    var r = eo(this, e), s = (this.style.removeProperty(e), eo(this, e));
    return r === s ? null : r === n && s === o ? i : i = t(n = r, o = s);
  };
}
function hc(e) {
  return function() {
    this.style.removeProperty(e);
  };
}
function sm(e, t, n) {
  var o, i = n + "", r;
  return function() {
    var s = eo(this, e);
    return s === i ? null : s === o ? r : r = t(o = s, n);
  };
}
function lm(e, t, n) {
  var o, i, r;
  return function() {
    var s = eo(this, e), l = n(this), a = l + "";
    return l == null && (a = l = (this.style.removeProperty(e), eo(this, e))), s === a ? null : s === o && a === i ? r : (i = a, r = t(o = s, l));
  };
}
function am(e, t) {
  var n, o, i, r = "style." + t, s = "end." + r, l;
  return function() {
    var a = Ut(this, e), u = a.on, c = a.value[r] == null ? l || (l = hc(t)) : void 0;
    (u !== n || i !== c) && (o = (n = u).copy()).on(s, i = c), a.on = o;
  };
}
function um(e, t, n) {
  var o = (e += "") == "transform" ? cv : fc;
  return t == null ? this.styleTween(e, rm(e, o)).on("end.style." + e, hc(e)) : typeof t == "function" ? this.styleTween(e, lm(e, o, Ps(this, "style." + e, t))).each(am(this._id, e)) : this.styleTween(e, sm(e, o, t), n).on("end.style." + e, null);
}
function cm(e, t, n) {
  return function(o) {
    this.style.setProperty(e, t.call(this, o), n);
  };
}
function dm(e, t, n) {
  var o, i;
  function r() {
    var s = t.apply(this, arguments);
    return s !== i && (o = (i = s) && cm(e, s, n)), o;
  }
  return r._value = t, r;
}
function fm(e, t, n) {
  var o = "style." + (e += "");
  if (arguments.length < 2)
    return (o = this.tween(o)) && o._value;
  if (t == null)
    return this.tween(o, null);
  if (typeof t != "function")
    throw new Error();
  return this.tween(o, dm(e, t, n ?? ""));
}
function hm(e) {
  return function() {
    this.textContent = e;
  };
}
function pm(e) {
  return function() {
    var t = e(this);
    this.textContent = t ?? "";
  };
}
function gm(e) {
  return this.tween("text", typeof e == "function" ? pm(Ps(this, "text", e)) : hm(e == null ? "" : e + ""));
}
function vm(e) {
  return function(t) {
    this.textContent = e.call(this, t);
  };
}
function mm(e) {
  var t, n;
  function o() {
    var i = e.apply(this, arguments);
    return i !== n && (t = (n = i) && vm(i)), t;
  }
  return o._value = e, o;
}
function ym(e) {
  var t = "text";
  if (arguments.length < 1)
    return (t = this.tween(t)) && t._value;
  if (e == null)
    return this.tween(t, null);
  if (typeof e != "function")
    throw new Error();
  return this.tween(t, mm(e));
}
function _m() {
  for (var e = this._name, t = this._id, n = pc(), o = this._groups, i = o.length, r = 0; r < i; ++r)
    for (var s = o[r], l = s.length, a, u = 0; u < l; ++u)
      if (a = s[u]) {
        var c = Tt(a, t);
        sr(a, e, n, u, s, {
          time: c.time + c.delay + c.duration,
          delay: 0,
          duration: c.duration,
          ease: c.ease
        });
      }
  return new sn(o, this._parents, e, n);
}
function wm() {
  var e, t, n = this, o = n._id, i = n.size();
  return new Promise(function(r, s) {
    var l = { value: s }, a = { value: function() {
      --i === 0 && r();
    } };
    n.each(function() {
      var u = Ut(this, o), c = u.on;
      c !== e && (t = (e = c).copy(), t._.cancel.push(l), t._.interrupt.push(l), t._.end.push(a)), u.on = t;
    }), i === 0 && r();
  });
}
var bm = 0;
function sn(e, t, n, o) {
  this._groups = e, this._parents = t, this._name = n, this._id = o;
}
function pc() {
  return ++bm;
}
var Xt = Wo.prototype;
sn.prototype = {
  constructor: sn,
  select: tm,
  selectAll: nm,
  selectChild: Xt.selectChild,
  selectChildren: Xt.selectChildren,
  filter: Kv,
  merge: jv,
  selection: im,
  transition: _m,
  call: Xt.call,
  nodes: Xt.nodes,
  node: Xt.node,
  size: Xt.size,
  empty: Xt.empty,
  each: Xt.each,
  on: Jv,
  attr: Pv,
  attrTween: Vv,
  style: um,
  styleTween: fm,
  text: gm,
  textTween: ym,
  remove: em,
  tween: Cv,
  delay: Hv,
  duration: Uv,
  ease: Yv,
  easeVarying: Xv,
  end: wm,
  [Symbol.iterator]: Xt[Symbol.iterator]
};
function xm(e) {
  return ((e *= 2) <= 1 ? e * e * e : (e -= 2) * e * e + 2) / 2;
}
var Sm = {
  time: null,
  // Set on use.
  delay: 0,
  duration: 250,
  ease: xm
};
function Em(e, t) {
  for (var n; !(n = e.__transition) || !(n = n[t]); )
    if (!(e = e.parentNode))
      throw new Error(`transition ${t} not found`);
  return n;
}
function Cm(e) {
  var t, n;
  e instanceof sn ? (t = e._id, e = e._name) : (t = pc(), (n = Sm).time = Is(), e = e == null ? null : e + "");
  for (var o = this._groups, i = o.length, r = 0; r < i; ++r)
    for (var s = o[r], l = s.length, a, u = 0; u < l; ++u)
      (a = s[u]) && sr(a, e, t, u, s, n || Em(a, t));
  return new sn(o, this._parents, e, t);
}
Wo.prototype.interrupt = xv;
Wo.prototype.transition = Cm;
const si = (e) => () => e;
function Nm(e, {
  sourceEvent: t,
  target: n,
  transform: o,
  dispatch: i
}) {
  Object.defineProperties(this, {
    type: { value: e, enumerable: !0, configurable: !0 },
    sourceEvent: { value: t, enumerable: !0, configurable: !0 },
    target: { value: n, enumerable: !0, configurable: !0 },
    transform: { value: o, enumerable: !0, configurable: !0 },
    _: { value: i }
  });
}
function Jt(e, t, n) {
  this.k = e, this.x = t, this.y = n;
}
Jt.prototype = {
  constructor: Jt,
  scale: function(e) {
    return e === 1 ? this : new Jt(this.k * e, this.x, this.y);
  },
  translate: function(e, t) {
    return e === 0 & t === 0 ? this : new Jt(this.k, this.x + this.k * e, this.y + this.k * t);
  },
  apply: function(e) {
    return [e[0] * this.k + this.x, e[1] * this.k + this.y];
  },
  applyX: function(e) {
    return e * this.k + this.x;
  },
  applyY: function(e) {
    return e * this.k + this.y;
  },
  invert: function(e) {
    return [(e[0] - this.x) / this.k, (e[1] - this.y) / this.k];
  },
  invertX: function(e) {
    return (e - this.x) / this.k;
  },
  invertY: function(e) {
    return (e - this.y) / this.k;
  },
  rescaleX: function(e) {
    return e.copy().domain(e.range().map(this.invertX, this).map(e.invert, e));
  },
  rescaleY: function(e) {
    return e.copy().domain(e.range().map(this.invertY, this).map(e.invert, e));
  },
  toString: function() {
    return "translate(" + this.x + "," + this.y + ") scale(" + this.k + ")";
  }
};
var no = new Jt(1, 0, 0);
Jt.prototype;
function Tr(e) {
  e.stopImmediatePropagation();
}
function co(e) {
  e.preventDefault(), e.stopImmediatePropagation();
}
function km(e) {
  return (!e.ctrlKey || e.type === "wheel") && !e.button;
}
function Tm() {
  var e = this;
  return e instanceof SVGElement ? (e = e.ownerSVGElement || e, e.hasAttribute("viewBox") ? (e = e.viewBox.baseVal, [[e.x, e.y], [e.x + e.width, e.y + e.height]]) : [[0, 0], [e.width.baseVal.value, e.height.baseVal.value]]) : [[0, 0], [e.clientWidth, e.clientHeight]];
}
function Zl() {
  return this.__zoom || no;
}
function Mm(e) {
  return -e.deltaY * (e.deltaMode === 1 ? 0.05 : e.deltaMode ? 1 : 2e-3) * (e.ctrlKey ? 10 : 1);
}
function Im() {
  return navigator.maxTouchPoints || "ontouchstart" in this;
}
function $m(e, t, n) {
  var o = e.invertX(t[0][0]) - n[0][0], i = e.invertX(t[1][0]) - n[1][0], r = e.invertY(t[0][1]) - n[0][1], s = e.invertY(t[1][1]) - n[1][1];
  return e.translate(
    i > o ? (o + i) / 2 : Math.min(0, o) || Math.max(0, i),
    s > r ? (r + s) / 2 : Math.min(0, r) || Math.max(0, s)
  );
}
function Pm() {
  var e = km, t = Tm, n = $m, o = Mm, i = Im, r = [0, 1 / 0], s = [[-1 / 0, -1 / 0], [1 / 0, 1 / 0]], l = 250, a = _i, u = or("start", "zoom", "end"), c, d, v, y = 500, k = 150, C = 0, I = 10;
  function $(T) {
    T.property("__zoom", Zl).on("wheel.zoom", X, { passive: !1 }).on("mousedown.zoom", oe).on("dblclick.zoom", J).filter(i).on("touchstart.zoom", W).on("touchmove.zoom", P).on("touchend.zoom touchcancel.zoom", ce).style("-webkit-tap-highlight-color", "rgba(0,0,0,0)");
  }
  $.transform = function(T, G, D, L) {
    var F = T.selection ? T.selection() : T;
    F.property("__zoom", Zl), T !== F ? Y(T, G, D, L) : F.interrupt().each(function() {
      Z(this, arguments).event(L).start().zoom(null, typeof G == "function" ? G.apply(this, arguments) : G).end();
    });
  }, $.scaleBy = function(T, G, D, L) {
    $.scaleTo(T, function() {
      var F = this.__zoom.k, Q = typeof G == "function" ? G.apply(this, arguments) : G;
      return F * Q;
    }, D, L);
  }, $.scaleTo = function(T, G, D, L) {
    $.transform(T, function() {
      var F = t.apply(this, arguments), Q = this.__zoom, ee = D == null ? N(F) : typeof D == "function" ? D.apply(this, arguments) : D, ie = Q.invert(ee), le = typeof G == "function" ? G.apply(this, arguments) : G;
      return n(S(V(Q, le), ee, ie), F, s);
    }, D, L);
  }, $.translateBy = function(T, G, D, L) {
    $.transform(T, function() {
      return n(this.__zoom.translate(
        typeof G == "function" ? G.apply(this, arguments) : G,
        typeof D == "function" ? D.apply(this, arguments) : D
      ), t.apply(this, arguments), s);
    }, null, L);
  }, $.translateTo = function(T, G, D, L, F) {
    $.transform(T, function() {
      var Q = t.apply(this, arguments), ee = this.__zoom, ie = L == null ? N(Q) : typeof L == "function" ? L.apply(this, arguments) : L;
      return n(no.translate(ie[0], ie[1]).scale(ee.k).translate(
        typeof G == "function" ? -G.apply(this, arguments) : -G,
        typeof D == "function" ? -D.apply(this, arguments) : -D
      ), Q, s);
    }, L, F);
  };
  function V(T, G) {
    return G = Math.max(r[0], Math.min(r[1], G)), G === T.k ? T : new Jt(G, T.x, T.y);
  }
  function S(T, G, D) {
    var L = G[0] - D[0] * T.k, F = G[1] - D[1] * T.k;
    return L === T.x && F === T.y ? T : new Jt(T.k, L, F);
  }
  function N(T) {
    return [(+T[0][0] + +T[1][0]) / 2, (+T[0][1] + +T[1][1]) / 2];
  }
  function Y(T, G, D, L) {
    T.on("start.zoom", function() {
      Z(this, arguments).event(L).start();
    }).on("interrupt.zoom end.zoom", function() {
      Z(this, arguments).event(L).end();
    }).tween("zoom", function() {
      var F = this, Q = arguments, ee = Z(F, Q).event(L), ie = t.apply(F, Q), le = D == null ? N(ie) : typeof D == "function" ? D.apply(F, Q) : D, we = Math.max(ie[1][0] - ie[0][0], ie[1][1] - ie[0][1]), Se = F.__zoom, ae = typeof G == "function" ? G.apply(F, Q) : G, re = a(Se.invert(le).concat(we / Se.k), ae.invert(le).concat(we / ae.k));
      return function(de) {
        if (de === 1)
          de = ae;
        else {
          var ke = re(de), $e = we / ke[2];
          de = new Jt($e, le[0] - ke[0] * $e, le[1] - ke[1] * $e);
        }
        ee.zoom(null, de);
      };
    });
  }
  function Z(T, G, D) {
    return !D && T.__zooming || new q(T, G);
  }
  function q(T, G) {
    this.that = T, this.args = G, this.active = 0, this.sourceEvent = null, this.extent = t.apply(T, G), this.taps = 0;
  }
  q.prototype = {
    event: function(T) {
      return T && (this.sourceEvent = T), this;
    },
    start: function() {
      return ++this.active === 1 && (this.that.__zooming = this, this.emit("start")), this;
    },
    zoom: function(T, G) {
      return this.mouse && T !== "mouse" && (this.mouse[1] = G.invert(this.mouse[0])), this.touch0 && T !== "touch" && (this.touch0[1] = G.invert(this.touch0[0])), this.touch1 && T !== "touch" && (this.touch1[1] = G.invert(this.touch1[0])), this.that.__zoom = G, this.emit("zoom"), this;
    },
    end: function() {
      return --this.active === 0 && (delete this.that.__zooming, this.emit("end")), this;
    },
    emit: function(T) {
      var G = Et(this.that).datum();
      u.call(
        T,
        this.that,
        new Nm(T, {
          sourceEvent: this.sourceEvent,
          target: $,
          transform: this.that.__zoom,
          dispatch: u
        }),
        G
      );
    }
  };
  function X(T, ...G) {
    if (!e.apply(this, arguments))
      return;
    var D = Z(this, G).event(T), L = this.__zoom, F = Math.max(r[0], Math.min(r[1], L.k * Math.pow(2, o.apply(this, arguments)))), Q = Dt(T);
    if (D.wheel)
      (D.mouse[0][0] !== Q[0] || D.mouse[0][1] !== Q[1]) && (D.mouse[1] = L.invert(D.mouse[0] = Q)), clearTimeout(D.wheel);
    else {
      if (L.k === F)
        return;
      D.mouse = [Q, L.invert(Q)], xi(this), D.start();
    }
    co(T), D.wheel = setTimeout(ee, k), D.zoom("mouse", n(S(V(L, F), D.mouse[0], D.mouse[1]), D.extent, s));
    function ee() {
      D.wheel = null, D.end();
    }
  }
  function oe(T, ...G) {
    if (v || !e.apply(this, arguments))
      return;
    var D = T.currentTarget, L = Z(this, G, !0).event(T), F = Et(T.view).on("mousemove.zoom", le, !0).on("mouseup.zoom", we, !0), Q = Dt(T, D), ee = T.clientX, ie = T.clientY;
    ec(T.view), Tr(T), L.mouse = [Q, this.__zoom.invert(Q)], xi(this), L.start();
    function le(Se) {
      if (co(Se), !L.moved) {
        var ae = Se.clientX - ee, re = Se.clientY - ie;
        L.moved = ae * ae + re * re > C;
      }
      L.event(Se).zoom("mouse", n(S(L.that.__zoom, L.mouse[0] = Dt(Se, D), L.mouse[1]), L.extent, s));
    }
    function we(Se) {
      F.on("mousemove.zoom mouseup.zoom", null), tc(Se.view, L.moved), co(Se), L.event(Se).end();
    }
  }
  function J(T, ...G) {
    if (e.apply(this, arguments)) {
      var D = this.__zoom, L = Dt(T.changedTouches ? T.changedTouches[0] : T, this), F = D.invert(L), Q = D.k * (T.shiftKey ? 0.5 : 2), ee = n(S(V(D, Q), L, F), t.apply(this, G), s);
      co(T), l > 0 ? Et(this).transition().duration(l).call(Y, ee, L, T) : Et(this).call($.transform, ee, L, T);
    }
  }
  function W(T, ...G) {
    if (e.apply(this, arguments)) {
      var D = T.touches, L = D.length, F = Z(this, G, T.changedTouches.length === L).event(T), Q, ee, ie, le;
      for (Tr(T), ee = 0; ee < L; ++ee)
        ie = D[ee], le = Dt(ie, this), le = [le, this.__zoom.invert(le), ie.identifier], F.touch0 ? !F.touch1 && F.touch0[2] !== le[2] && (F.touch1 = le, F.taps = 0) : (F.touch0 = le, Q = !0, F.taps = 1 + !!c);
      c && (c = clearTimeout(c)), Q && (F.taps < 2 && (d = le[0], c = setTimeout(function() {
        c = null;
      }, y)), xi(this), F.start());
    }
  }
  function P(T, ...G) {
    if (this.__zooming) {
      var D = Z(this, G).event(T), L = T.changedTouches, F = L.length, Q, ee, ie, le;
      for (co(T), Q = 0; Q < F; ++Q)
        ee = L[Q], ie = Dt(ee, this), D.touch0 && D.touch0[2] === ee.identifier ? D.touch0[0] = ie : D.touch1 && D.touch1[2] === ee.identifier && (D.touch1[0] = ie);
      if (ee = D.that.__zoom, D.touch1) {
        var we = D.touch0[0], Se = D.touch0[1], ae = D.touch1[0], re = D.touch1[1], de = (de = ae[0] - we[0]) * de + (de = ae[1] - we[1]) * de, ke = (ke = re[0] - Se[0]) * ke + (ke = re[1] - Se[1]) * ke;
        ee = V(ee, Math.sqrt(de / ke)), ie = [(we[0] + ae[0]) / 2, (we[1] + ae[1]) / 2], le = [(Se[0] + re[0]) / 2, (Se[1] + re[1]) / 2];
      } else if (D.touch0)
        ie = D.touch0[0], le = D.touch0[1];
      else
        return;
      D.zoom("touch", n(S(ee, ie, le), D.extent, s));
    }
  }
  function ce(T, ...G) {
    if (this.__zooming) {
      var D = Z(this, G).event(T), L = T.changedTouches, F = L.length, Q, ee;
      for (Tr(T), v && clearTimeout(v), v = setTimeout(function() {
        v = null;
      }, y), Q = 0; Q < F; ++Q)
        ee = L[Q], D.touch0 && D.touch0[2] === ee.identifier ? delete D.touch0 : D.touch1 && D.touch1[2] === ee.identifier && delete D.touch1;
      if (D.touch1 && !D.touch0 && (D.touch0 = D.touch1, delete D.touch1), D.touch0)
        D.touch0[1] = this.__zoom.invert(D.touch0[0]);
      else if (D.end(), D.taps === 2 && (ee = Dt(ee, this), Math.hypot(d[0] - ee[0], d[1] - ee[1]) < I)) {
        var ie = Et(this).on("dblclick.zoom");
        ie && ie.apply(this, arguments);
      }
    }
  }
  return $.wheelDelta = function(T) {
    return arguments.length ? (o = typeof T == "function" ? T : si(+T), $) : o;
  }, $.filter = function(T) {
    return arguments.length ? (e = typeof T == "function" ? T : si(!!T), $) : e;
  }, $.touchable = function(T) {
    return arguments.length ? (i = typeof T == "function" ? T : si(!!T), $) : i;
  }, $.extent = function(T) {
    return arguments.length ? (t = typeof T == "function" ? T : si([[+T[0][0], +T[0][1]], [+T[1][0], +T[1][1]]]), $) : t;
  }, $.scaleExtent = function(T) {
    return arguments.length ? (r[0] = +T[0], r[1] = +T[1], $) : [r[0], r[1]];
  }, $.translateExtent = function(T) {
    return arguments.length ? (s[0][0] = +T[0][0], s[1][0] = +T[1][0], s[0][1] = +T[0][1], s[1][1] = +T[1][1], $) : [[s[0][0], s[0][1]], [s[1][0], s[1][1]]];
  }, $.constrain = function(T) {
    return arguments.length ? (n = T, $) : n;
  }, $.duration = function(T) {
    return arguments.length ? (l = +T, $) : l;
  }, $.interpolate = function(T) {
    return arguments.length ? (a = T, $) : a;
  }, $.on = function() {
    var T = u.on.apply(u, arguments);
    return T === u ? $ : T;
  }, $.clickDistance = function(T) {
    return arguments.length ? (C = (T = +T) * T, $) : Math.sqrt(C);
  }, $.tapDistance = function(T) {
    return arguments.length ? (I = +T, $) : I;
  }, $;
}
var he = /* @__PURE__ */ ((e) => (e.Left = "left", e.Top = "top", e.Right = "right", e.Bottom = "bottom", e))(he || {}), As = /* @__PURE__ */ ((e) => (e.Partial = "partial", e.Full = "full", e))(As || {}), Cn = /* @__PURE__ */ ((e) => (e.Bezier = "default", e.SimpleBezier = "simple-bezier", e.Straight = "straight", e.Step = "step", e.SmoothStep = "smoothstep", e))(Cn || {}), vn = /* @__PURE__ */ ((e) => (e.Strict = "strict", e.Loose = "loose", e))(vn || {}), ns = /* @__PURE__ */ ((e) => (e.Arrow = "arrow", e.ArrowClosed = "arrowclosed", e))(ns || {}), Co = /* @__PURE__ */ ((e) => (e.Free = "free", e.Vertical = "vertical", e.Horizontal = "horizontal", e))(Co || {}), gc = /* @__PURE__ */ ((e) => (e.TopLeft = "top-left", e.TopCenter = "top-center", e.TopRight = "top-right", e.BottomLeft = "bottom-left", e.BottomCenter = "bottom-center", e.BottomRight = "bottom-right", e))(gc || {});
const Am = ["INPUT", "SELECT", "TEXTAREA"], Dm = typeof document < "u" ? document : null;
function os(e) {
  var t, n;
  const o = ((n = (t = e.composedPath) == null ? void 0 : t.call(e)) == null ? void 0 : n[0]) || e.target, i = typeof o?.hasAttribute == "function" ? o.hasAttribute("contenteditable") : !1, r = typeof o?.closest == "function" ? o.closest(".nokey") : null;
  return Am.includes(o?.nodeName) || i || !!r;
}
function Om(e) {
  return e.ctrlKey || e.metaKey || e.shiftKey || e.altKey;
}
function ql(e, t, n, o) {
  const i = t.replace("+", `
`).replace(`

`, `
+`).split(`
`).map((s) => s.trim().toLowerCase());
  if (i.length === 1)
    return e.toLowerCase() === t.toLowerCase();
  o || n.add(e.toLowerCase());
  const r = i.every(
    (s, l) => n.has(s) && Array.from(n.values())[l] === i[l]
  );
  return o && n.delete(e.toLowerCase()), r;
}
function Rm(e, t) {
  return (n) => {
    if (!n.code && !n.key)
      return !1;
    const o = Vm(n.code, e);
    return Array.isArray(e) ? e.some((i) => ql(n[o], i, t, n.type === "keyup")) : ql(n[o], e, t, n.type === "keyup");
  };
}
function Vm(e, t) {
  return t.includes(e) ? "code" : "key";
}
function No(e, t) {
  const n = ve(() => Te(t?.target) ?? Dm), o = pn(Te(e) === !0);
  let i = !1;
  const r = /* @__PURE__ */ new Set();
  let s = a(Te(e));
  Me(
    () => Te(e),
    (u, c) => {
      typeof c == "boolean" && typeof u != "boolean" && l(), s = a(u);
    },
    {
      immediate: !0
    }
  ), Lu(["blur", "contextmenu"], l), Al(
    (...u) => s(...u),
    (u) => {
      var c, d;
      const v = Te(t?.actInsideInputWithModifier) ?? !0, y = Te(t?.preventDefault) ?? !1;
      if (i = Om(u), (!i || i && !v) && os(u))
        return;
      const C = ((d = (c = u.composedPath) == null ? void 0 : c.call(u)) == null ? void 0 : d[0]) || u.target, I = C?.nodeName === "BUTTON" || C?.nodeName === "A";
      !y && (i || !I) && u.preventDefault(), o.value = !0;
    },
    { eventName: "keydown", target: n }
  ), Al(
    (...u) => s(...u),
    (u) => {
      const c = Te(t?.actInsideInputWithModifier) ?? !0;
      if (o.value) {
        if ((!i || i && !c) && os(u))
          return;
        i = !1, o.value = !1;
      }
    },
    { eventName: "keyup", target: n }
  );
  function l() {
    i = !1, r.clear(), o.value = Te(e) === !0;
  }
  function a(u) {
    return u === null ? (l(), () => !1) : typeof u == "boolean" ? (l(), o.value = u, () => !1) : Array.isArray(u) || typeof u == "string" ? Rm(u, r) : u;
  }
  return o;
}
const vc = "vue-flow__node-desc", mc = "vue-flow__edge-desc", Bm = "vue-flow__aria-live", yc = ["Enter", " ", "Escape"], Zn = {
  ArrowUp: { x: 0, y: -1 },
  ArrowDown: { x: 0, y: 1 },
  ArrowLeft: { x: -1, y: 0 },
  ArrowRight: { x: 1, y: 0 }
};
function Hi(e) {
  return {
    ...e.computedPosition || { x: 0, y: 0 },
    width: e.dimensions.width || 0,
    height: e.dimensions.height || 0
  };
}
function Li(e, t) {
  const n = Math.max(0, Math.min(e.x + e.width, t.x + t.width) - Math.max(e.x, t.x)), o = Math.max(0, Math.min(e.y + e.height, t.y + t.height) - Math.max(e.y, t.y));
  return Math.ceil(n * o);
}
function lr(e) {
  return {
    width: e.offsetWidth,
    height: e.offsetHeight
  };
}
function Dn(e, t = 0, n = 1) {
  return Math.min(Math.max(e, t), n);
}
function _c(e, t) {
  return {
    x: Dn(e.x, t[0][0], t[1][0]),
    y: Dn(e.y, t[0][1], t[1][1])
  };
}
function Jl(e) {
  const t = e.getRootNode();
  return "elementFromPoint" in t ? t : window.document;
}
function mn(e) {
  return e && typeof e == "object" && "id" in e && "source" in e && "target" in e;
}
function In(e) {
  return e && typeof e == "object" && "id" in e && "position" in e && !mn(e);
}
function go(e) {
  return In(e) && "computedPosition" in e;
}
function li(e) {
  return !Number.isNaN(e) && Number.isFinite(e);
}
function zm(e) {
  return li(e.width) && li(e.height) && li(e.x) && li(e.y);
}
function Hm(e, t, n) {
  const o = {
    id: e.id.toString(),
    type: e.type ?? "default",
    dimensions: _o({
      width: 0,
      height: 0
    }),
    computedPosition: _o({
      z: 0,
      ...e.position
    }),
    // todo: shouldn't be defined initially, as we want to use handleBounds to check if a node was actually initialized or not
    handleBounds: {
      source: [],
      target: []
    },
    draggable: void 0,
    selectable: void 0,
    connectable: void 0,
    focusable: void 0,
    selected: !1,
    dragging: !1,
    resizing: !1,
    initialized: !1,
    isParent: !1,
    position: {
      x: 0,
      y: 0
    },
    data: Ke(e.data) ? e.data : {},
    events: _o(Ke(e.events) ? e.events : {})
  };
  return Object.assign(t ?? o, e, { id: e.id.toString(), parentNode: n });
}
function wc(e, t, n) {
  var o, i;
  const r = {
    id: e.id.toString(),
    type: e.type ?? t?.type ?? "default",
    source: e.source.toString(),
    target: e.target.toString(),
    sourceHandle: (o = e.sourceHandle) == null ? void 0 : o.toString(),
    targetHandle: (i = e.targetHandle) == null ? void 0 : i.toString(),
    updatable: e.updatable ?? n?.updatable,
    selectable: e.selectable ?? n?.selectable,
    focusable: e.focusable ?? n?.focusable,
    data: Ke(e.data) ? e.data : {},
    events: _o(Ke(e.events) ? e.events : {}),
    label: e.label ?? "",
    interactionWidth: e.interactionWidth ?? n?.interactionWidth,
    ...n ?? {}
  };
  return Object.assign(t ?? r, e, { id: e.id.toString() });
}
function bc(e, t, n, o) {
  const i = typeof e == "string" ? e : e.id, r = /* @__PURE__ */ new Set(), s = o === "source" ? "target" : "source";
  for (const l of n)
    l[s] === i && r.add(l[o]);
  return t.filter((l) => r.has(l.id));
}
function Lm(...e) {
  if (e.length === 3) {
    const [r, s, l] = e;
    return bc(r, s, l, "target");
  }
  const [t, n] = e, o = typeof t == "string" ? t : t.id;
  return n.filter((r) => mn(r) && r.source === o).map((r) => n.find((s) => In(s) && s.id === r.target));
}
function Fm(...e) {
  if (e.length === 3) {
    const [r, s, l] = e;
    return bc(r, s, l, "source");
  }
  const [t, n] = e, o = typeof t == "string" ? t : t.id;
  return n.filter((r) => mn(r) && r.target === o).map((r) => n.find((s) => In(s) && s.id === r.source));
}
function xc({ source: e, sourceHandle: t, target: n, targetHandle: o }) {
  return `vueflow__edge-${e}${t ?? ""}-${n}${o ?? ""}`;
}
function Um(e, t) {
  return t.some(
    (n) => mn(n) && n.source === e.source && n.target === e.target && (n.sourceHandle === e.sourceHandle || !n.sourceHandle && !e.sourceHandle) && (n.targetHandle === e.targetHandle || !n.targetHandle && !e.targetHandle)
  );
}
function Bo({ x: e, y: t }, { x: n, y: o, zoom: i }) {
  return {
    x: e * i + n,
    y: t * i + o
  };
}
function zo({ x: e, y: t }, { x: n, y: o, zoom: i }, r = !1, s = [1, 1]) {
  const l = {
    x: (e - n) / i,
    y: (t - o) / i
  };
  return r ? ar(l, s) : l;
}
function Gm(e, t) {
  return {
    x: Math.min(e.x, t.x),
    y: Math.min(e.y, t.y),
    x2: Math.max(e.x2, t.x2),
    y2: Math.max(e.y2, t.y2)
  };
}
function Sc({ x: e, y: t, width: n, height: o }) {
  return {
    x: e,
    y: t,
    x2: e + n,
    y2: t + o
  };
}
function Ym({ x: e, y: t, x2: n, y2: o }) {
  return {
    x: e,
    y: t,
    width: n - e,
    height: o - t
  };
}
function Ec(e) {
  let t = {
    x: Number.POSITIVE_INFINITY,
    y: Number.POSITIVE_INFINITY,
    x2: Number.NEGATIVE_INFINITY,
    y2: Number.NEGATIVE_INFINITY
  };
  for (let n = 0; n < e.length; n++) {
    const o = e[n];
    t = Gm(
      t,
      Sc({
        ...o.computedPosition,
        ...o.dimensions
      })
    );
  }
  return Ym(t);
}
function Cc(e, t, n = { x: 0, y: 0, zoom: 1 }, o = !1, i = !1) {
  const r = {
    ...zo(t, n),
    width: t.width / n.zoom,
    height: t.height / n.zoom
  }, s = [];
  for (const l of e) {
    const { dimensions: a, selectable: u = !0, hidden: c = !1 } = l, d = a.width ?? l.width ?? null, v = a.height ?? l.height ?? null;
    if (i && !u || c)
      continue;
    const y = Li(r, Hi(l)), k = d === null || v === null, C = o && y > 0, I = (d ?? 0) * (v ?? 0);
    (k || C || y >= I || l.dragging) && s.push(l);
  }
  return s;
}
function Nc(e, t) {
  const n = /* @__PURE__ */ new Set();
  if (typeof e == "string")
    n.add(e);
  else if (e.length >= 1)
    for (const o of e)
      n.add(o.id);
  return t.filter((o) => n.has(o.source) || n.has(o.target));
}
function zn(e, t) {
  if (typeof e == "number")
    return Math.floor((t - t / (1 + e)) * 0.5);
  if (typeof e == "string" && e.endsWith("px")) {
    const n = Number.parseFloat(e);
    if (!Number.isNaN(n))
      return Math.floor(n);
  }
  if (typeof e == "string" && e.endsWith("%")) {
    const n = Number.parseFloat(e);
    if (!Number.isNaN(n))
      return Math.floor(t * n * 0.01);
  }
  return Ko(`The padding value "${e}" is invalid. Please provide a number or a string with a valid unit (px or %).`), 0;
}
function Wm(e, t, n) {
  if (typeof e == "string" || typeof e == "number") {
    const o = zn(e, n), i = zn(e, t);
    return {
      top: o,
      right: i,
      bottom: o,
      left: i,
      x: i * 2,
      y: o * 2
    };
  }
  if (typeof e == "object") {
    const o = zn(e.top ?? e.y ?? 0, n), i = zn(e.bottom ?? e.y ?? 0, n), r = zn(e.left ?? e.x ?? 0, t), s = zn(e.right ?? e.x ?? 0, t);
    return { top: o, right: s, bottom: i, left: r, x: r + s, y: o + i };
  }
  return { top: 0, right: 0, bottom: 0, left: 0, x: 0, y: 0 };
}
function Xm(e, t, n, o, i, r) {
  const { x: s, y: l } = Bo(e, { x: t, y: n, zoom: o }), { x: a, y: u } = Bo(
    { x: e.x + e.width, y: e.y + e.height },
    {
      x: t,
      y: n,
      zoom: o
    }
  ), c = i - a, d = r - u;
  return {
    left: Math.floor(s),
    top: Math.floor(l),
    right: Math.floor(c),
    bottom: Math.floor(d)
  };
}
function Ql(e, t, n, o, i, r = 0.1) {
  const s = Wm(r, t, n), l = (t - s.x) / e.width, a = (n - s.y) / e.height, u = Math.min(l, a), c = Dn(u, o, i), d = e.x + e.width / 2, v = e.y + e.height / 2, y = t / 2 - d * c, k = n / 2 - v * c, C = Xm(e, y, k, c, t, n), I = {
    left: Math.min(C.left - s.left, 0),
    top: Math.min(C.top - s.top, 0),
    right: Math.min(C.right - s.right, 0),
    bottom: Math.min(C.bottom - s.bottom, 0)
  };
  return {
    x: y - I.left + I.right,
    y: k - I.top + I.bottom,
    zoom: c
  };
}
function Km(e, t) {
  return {
    x: t.x + e.x,
    y: t.y + e.y,
    z: (e.z > t.z ? e.z : t.z) + 1
  };
}
function kc(e, t) {
  if (!e.parentNode)
    return !1;
  const n = t.get(e.parentNode);
  return n ? n.selected ? !0 : kc(n, t) : !1;
}
function Ho(e, t) {
  return typeof e > "u" ? "" : typeof e == "string" ? e : `${t ? `${t}__` : ""}${Object.keys(e).sort().map((o) => `${o}=${e[o]}`).join("&")}`;
}
function ea(e) {
  const t = e.ctrlKey && Fi() ? 10 : 1;
  return -e.deltaY * (e.deltaMode === 1 ? 0.05 : e.deltaMode ? 1 : 2e-3) * t;
}
function ta(e, t, n) {
  return e < t ? Dn(Math.abs(e - t), 1, t) / t : e > n ? -Dn(Math.abs(e - n), 1, t) / t : 0;
}
function Tc(e, t, n = 15, o = 40) {
  const i = ta(e.x, o, t.width - o) * n, r = ta(e.y, o, t.height - o) * n;
  return [i, r];
}
function Mr(e, t) {
  if (t) {
    const n = e.position.x + e.dimensions.width - t.dimensions.width, o = e.position.y + e.dimensions.height - t.dimensions.height;
    if (n > 0 || o > 0 || e.position.x < 0 || e.position.y < 0) {
      let i = {};
      if (typeof t.style == "function" ? i = { ...t.style(t) } : t.style && (i = { ...t.style }), i.width = i.width ?? `${t.dimensions.width}px`, i.height = i.height ?? `${t.dimensions.height}px`, n > 0)
        if (typeof i.width == "string") {
          const r = Number(i.width.replace("px", ""));
          i.width = `${r + n}px`;
        } else
          i.width += n;
      if (o > 0)
        if (typeof i.height == "string") {
          const r = Number(i.height.replace("px", ""));
          i.height = `${r + o}px`;
        } else
          i.height += o;
      if (e.position.x < 0) {
        const r = Math.abs(e.position.x);
        if (t.position.x = t.position.x - r, typeof i.width == "string") {
          const s = Number(i.width.replace("px", ""));
          i.width = `${s + r}px`;
        } else
          i.width += r;
        e.position.x = 0;
      }
      if (e.position.y < 0) {
        const r = Math.abs(e.position.y);
        if (t.position.y = t.position.y - r, typeof i.height == "string") {
          const s = Number(i.height.replace("px", ""));
          i.height = `${s + r}px`;
        } else
          i.height += r;
        e.position.y = 0;
      }
      t.dimensions.width = Number(i.width.toString().replace("px", "")), t.dimensions.height = Number(i.height.toString().replace("px", "")), typeof t.style == "function" ? t.style = (r) => {
        const s = t.style;
        return {
          ...s(r),
          ...i
        };
      } : t.style = {
        ...t.style,
        ...i
      };
    }
  }
}
function na(e, t) {
  var n, o;
  const i = e.filter((s) => s.type === "add" || s.type === "remove");
  for (const s of i)
    if (s.type === "add")
      t.findIndex((a) => a.id === s.item.id) === -1 && t.push(s.item);
    else if (s.type === "remove") {
      const l = t.findIndex((a) => a.id === s.id);
      l !== -1 && t.splice(l, 1);
    }
  const r = t.map((s) => s.id);
  for (const s of t)
    for (const l of e)
      if (l.id === s.id)
        switch (l.type) {
          case "select":
            s.selected = l.selected;
            break;
          case "position":
            if (go(s) && (typeof l.position < "u" && (s.position = l.position), typeof l.dragging < "u" && (s.dragging = l.dragging), s.expandParent && s.parentNode)) {
              const a = t[r.indexOf(s.parentNode)];
              a && go(a) && Mr(s, a);
            }
            break;
          case "dimensions":
            if (go(s) && (typeof l.dimensions < "u" && (s.dimensions = l.dimensions), typeof l.updateStyle < "u" && l.updateStyle && (s.style = {
              ...s.style || {},
              width: `${(n = l.dimensions) == null ? void 0 : n.width}px`,
              height: `${(o = l.dimensions) == null ? void 0 : o.height}px`
            }), typeof l.resizing < "u" && (s.resizing = l.resizing), s.expandParent && s.parentNode)) {
              const a = t[r.indexOf(s.parentNode)];
              a && go(a) && (!!a.dimensions.width && !!a.dimensions.height ? Mr(s, a) : xt(() => {
                Mr(s, a);
              }));
            }
            break;
        }
  return t;
}
function un(e, t) {
  return {
    id: e,
    type: "select",
    selected: t
  };
}
function oa(e) {
  return {
    item: e,
    type: "add"
  };
}
function ia(e) {
  return {
    id: e,
    type: "remove"
  };
}
function ra(e, t, n, o, i) {
  return {
    id: e,
    source: t,
    target: n,
    sourceHandle: o || null,
    targetHandle: i || null,
    type: "remove"
  };
}
function fn(e, t = /* @__PURE__ */ new Set(), n = !1) {
  const o = [];
  for (const [i, r] of e) {
    const s = t.has(i);
    !(r.selected === void 0 && !s) && r.selected !== s && (n && (r.selected = s), o.push(un(r.id, s)));
  }
  return o;
}
const sa = () => {
};
function ue(e) {
  const t = /* @__PURE__ */ new Set();
  let n = sa, o = () => !1;
  const i = () => t.size > 0 || o(), r = (v) => {
    n = v;
  }, s = () => {
    n = sa;
  }, l = (v) => {
    o = v;
  }, a = () => {
    o = () => !1;
  }, u = (v) => {
    t.delete(v);
  };
  return {
    on: (v) => {
      t.add(v);
      const y = () => u(v);
      return Ao(y), { off: y };
    },
    off: u,
    trigger: (v) => {
      const y = [n];
      return i() ? y.push(...t) : e && y.push(e), Promise.allSettled(y.map((k) => k(v)));
    },
    hasListeners: i,
    listeners: t,
    setEmitter: r,
    removeEmitter: s,
    setHasEmitListeners: l,
    removeHasEmitListeners: a
  };
}
function la(e, t, n) {
  let o = e;
  do {
    if (o && o.matches(t))
      return !0;
    if (o === n)
      return !1;
    o = o.parentElement;
  } while (o);
  return !1;
}
function jm(e, t, n, o) {
  var i, r;
  const s = /* @__PURE__ */ new Map();
  for (const [l, a] of e)
    (a.selected || a.id === o) && (!a.parentNode || !kc(a, e)) && (a.draggable || t && typeof a.draggable > "u") && e.get(l) && s.set(l, {
      id: a.id,
      position: a.position || { x: 0, y: 0 },
      distance: {
        x: n.x - ((i = a.computedPosition) == null ? void 0 : i.x) || 0,
        y: n.y - ((r = a.computedPosition) == null ? void 0 : r.y) || 0
      },
      from: { x: a.computedPosition.x, y: a.computedPosition.y },
      extent: a.extent,
      parentNode: a.parentNode,
      dimensions: { ...a.dimensions },
      expandParent: a.expandParent
    });
  return Array.from(s.values());
}
function Ir({
  id: e,
  dragItems: t,
  findNode: n
}) {
  const o = [];
  for (const i of t) {
    const r = n(i.id);
    r && o.push(r);
  }
  return [e ? o.find((i) => i.id === e) : o[0], o];
}
function Mc(e) {
  if (Array.isArray(e))
    switch (e.length) {
      case 1:
        return [e[0], e[0], e[0], e[0]];
      case 2:
        return [e[0], e[1], e[0], e[1]];
      case 3:
        return [e[0], e[1], e[2], e[1]];
      case 4:
        return e;
      default:
        return [0, 0, 0, 0];
    }
  return [e, e, e, e];
}
function Zm(e, t, n) {
  const [o, i, r, s] = typeof e != "string" ? Mc(e.padding) : [0, 0, 0, 0];
  return n && typeof n.computedPosition.x < "u" && typeof n.computedPosition.y < "u" && typeof n.dimensions.width < "u" && typeof n.dimensions.height < "u" ? [
    [n.computedPosition.x + s, n.computedPosition.y + o],
    [
      n.computedPosition.x + n.dimensions.width - i,
      n.computedPosition.y + n.dimensions.height - r
    ]
  ] : !1;
}
function qm(e, t, n, o) {
  let i = e.extent || n;
  if ((i === "parent" || !Array.isArray(i) && i?.range === "parent") && !e.expandParent)
    if (e.parentNode && o && e.dimensions.width && e.dimensions.height) {
      const r = Zm(i, e, o);
      r && (i = r);
    } else
      t(new Qe(je.NODE_EXTENT_INVALID, e.id)), i = n;
  else if (Array.isArray(i)) {
    const r = o?.computedPosition.x || 0, s = o?.computedPosition.y || 0;
    i = [
      [i[0][0] + r, i[0][1] + s],
      [i[1][0] + r, i[1][1] + s]
    ];
  } else if (i !== "parent" && i?.range && Array.isArray(i.range)) {
    const [r, s, l, a] = Mc(i.padding), u = o?.computedPosition.x || 0, c = o?.computedPosition.y || 0;
    i = [
      [i.range[0][0] + u + a, i.range[0][1] + c + r],
      [i.range[1][0] + u - s, i.range[1][1] + c - l]
    ];
  }
  return i === "parent" ? [
    [Number.NEGATIVE_INFINITY, Number.NEGATIVE_INFINITY],
    [Number.POSITIVE_INFINITY, Number.POSITIVE_INFINITY]
  ] : i;
}
function Jm({ width: e, height: t }, n) {
  return [n[0], [n[1][0] - (e || 0), n[1][1] - (t || 0)]];
}
function Ds(e, t, n, o, i) {
  const r = Jm(e.dimensions, qm(e, n, o, i)), s = _c(t, r);
  return {
    position: {
      x: s.x - (i?.computedPosition.x || 0),
      y: s.y - (i?.computedPosition.y || 0)
    },
    computedPosition: s
  };
}
function oo(e, t, n = he.Left, o = !1) {
  const i = (t?.x ?? 0) + e.computedPosition.x, r = (t?.y ?? 0) + e.computedPosition.y, { width: s, height: l } = t ?? ny(e);
  if (o)
    return { x: i + s / 2, y: r + l / 2 };
  switch (t?.position ?? n) {
    case he.Top:
      return { x: i + s / 2, y: r };
    case he.Right:
      return { x: i + s, y: r + l / 2 };
    case he.Bottom:
      return { x: i + s / 2, y: r + l };
    case he.Left:
      return { x: i, y: r + l / 2 };
  }
}
function aa(e, t) {
  return e && (t ? e.find((n) => n.id === t) : e[0]) || null;
}
function Qm({
  sourcePos: e,
  targetPos: t,
  sourceWidth: n,
  sourceHeight: o,
  targetWidth: i,
  targetHeight: r,
  width: s,
  height: l,
  viewport: a
}) {
  const u = {
    x: Math.min(e.x, t.x),
    y: Math.min(e.y, t.y),
    x2: Math.max(e.x + n, t.x + i),
    y2: Math.max(e.y + o, t.y + r)
  };
  u.x === u.x2 && (u.x2 += 1), u.y === u.y2 && (u.y2 += 1);
  const c = Sc({
    x: (0 - a.x) / a.zoom,
    y: (0 - a.y) / a.zoom,
    width: s / a.zoom,
    height: l / a.zoom
  }), d = Math.max(0, Math.min(c.x2, u.x2) - Math.max(c.x, u.x)), v = Math.max(0, Math.min(c.y2, u.y2) - Math.max(c.y, u.y));
  return Math.ceil(d * v) > 0;
}
function ey(e, t, n = !1) {
  const o = typeof e.zIndex == "number";
  let i = o ? e.zIndex : 0;
  const r = t(e.source), s = t(e.target);
  return !r || !s ? 0 : (n && (i = o ? e.zIndex : Math.max(r.computedPosition.z || 0, s.computedPosition.z || 0)), i);
}
var je = /* @__PURE__ */ ((e) => (e.MISSING_STYLES = "MISSING_STYLES", e.MISSING_VIEWPORT_DIMENSIONS = "MISSING_VIEWPORT_DIMENSIONS", e.NODE_INVALID = "NODE_INVALID", e.NODE_NOT_FOUND = "NODE_NOT_FOUND", e.NODE_MISSING_PARENT = "NODE_MISSING_PARENT", e.NODE_TYPE_MISSING = "NODE_TYPE_MISSING", e.NODE_EXTENT_INVALID = "NODE_EXTENT_INVALID", e.EDGE_INVALID = "EDGE_INVALID", e.EDGE_NOT_FOUND = "EDGE_NOT_FOUND", e.EDGE_SOURCE_MISSING = "EDGE_SOURCE_MISSING", e.EDGE_TARGET_MISSING = "EDGE_TARGET_MISSING", e.EDGE_TYPE_MISSING = "EDGE_TYPE_MISSING", e.EDGE_SOURCE_TARGET_SAME = "EDGE_SOURCE_TARGET_SAME", e.EDGE_SOURCE_TARGET_MISSING = "EDGE_SOURCE_TARGET_MISSING", e.EDGE_ORPHANED = "EDGE_ORPHANED", e.USEVUEFLOW_OPTIONS = "USEVUEFLOW_OPTIONS", e))(je || {});
const ua = {
  MISSING_STYLES: () => "It seems that you haven't loaded the necessary styles. Please import '@vue-flow/core/dist/style.css' to ensure that the graph is rendered correctly",
  MISSING_VIEWPORT_DIMENSIONS: () => "The Vue Flow parent container needs a width and a height to render the graph",
  NODE_INVALID: (e) => `Node is invalid
Node: ${e}`,
  NODE_NOT_FOUND: (e) => `Node not found
Node: ${e}`,
  NODE_MISSING_PARENT: (e, t) => `Node is missing a parent
Node: ${e}
Parent: ${t}`,
  NODE_TYPE_MISSING: (e) => `Node type is missing
Type: ${e}`,
  NODE_EXTENT_INVALID: (e) => `Only child nodes can use a parent extent
Node: ${e}`,
  EDGE_INVALID: (e) => `An edge needs a source and a target
Edge: ${e}`,
  EDGE_SOURCE_MISSING: (e, t) => `Edge source is missing
Edge: ${e}
Source: ${t}`,
  EDGE_TARGET_MISSING: (e, t) => `Edge target is missing
Edge: ${e}
Target: ${t}`,
  EDGE_TYPE_MISSING: (e) => `Edge type is missing
Type: ${e}`,
  EDGE_SOURCE_TARGET_SAME: (e, t, n) => `Edge source and target are the same
Edge: ${e}
Source: ${t}
Target: ${n}`,
  EDGE_SOURCE_TARGET_MISSING: (e, t, n) => `Edge source or target is missing
Edge: ${e}
Source: ${t}
Target: ${n}`,
  EDGE_ORPHANED: (e) => `Edge was orphaned (suddenly missing source or target) and has been removed
Edge: ${e}`,
  EDGE_NOT_FOUND: (e) => `Edge not found
Edge: ${e}`,
  // deprecation errors
  USEVUEFLOW_OPTIONS: () => "The options parameter is deprecated and will be removed in the next major version. Please use the id parameter instead"
};
class Qe extends Error {
  constructor(t, ...n) {
    var o;
    super((o = ua[t]) == null ? void 0 : o.call(ua, ...n)), this.name = "VueFlowError", this.code = t, this.args = n;
  }
}
function Os(e) {
  return "clientX" in e;
}
function ty(e) {
  return "sourceEvent" in e;
}
function Vt(e, t) {
  const n = Os(e);
  let o, i;
  return n ? (o = e.clientX, i = e.clientY) : "touches" in e && e.touches.length > 0 ? (o = e.touches[0].clientX, i = e.touches[0].clientY) : "changedTouches" in e && e.changedTouches.length > 0 ? (o = e.changedTouches[0].clientX, i = e.changedTouches[0].clientY) : (o = 0, i = 0), {
    x: o - (t?.left ?? 0),
    y: i - (t?.top ?? 0)
  };
}
const Fi = () => {
  var e;
  return typeof navigator < "u" && ((e = navigator?.userAgent) == null ? void 0 : e.indexOf("Mac")) >= 0;
};
function ny(e) {
  var t, n;
  return {
    width: ((t = e.dimensions) == null ? void 0 : t.width) ?? e.width ?? 0,
    height: ((n = e.dimensions) == null ? void 0 : n.height) ?? e.height ?? 0
  };
}
function ar(e, t = [1, 1]) {
  return {
    x: t[0] * Math.round(e.x / t[0]),
    y: t[1] * Math.round(e.y / t[1])
  };
}
const oy = () => !0;
function $r(e) {
  e?.classList.remove("valid", "connecting", "vue-flow__handle-valid", "vue-flow__handle-connecting");
}
function iy(e, t, n) {
  const o = [], i = {
    x: e.x - n,
    y: e.y - n,
    width: n * 2,
    height: n * 2
  };
  for (const r of t.values())
    Li(i, Hi(r)) > 0 && o.push(r);
  return o;
}
const ry = 250;
function sy(e, t, n, o) {
  var i, r;
  let s = [], l = Number.POSITIVE_INFINITY;
  const a = iy(e, n, t + ry);
  for (const u of a) {
    const c = [...((i = u.handleBounds) == null ? void 0 : i.source) ?? [], ...((r = u.handleBounds) == null ? void 0 : r.target) ?? []];
    for (const d of c) {
      if (o.nodeId === d.nodeId && o.type === d.type && o.id === d.id)
        continue;
      const { x: v, y } = oo(u, d, d.position, !0), k = Math.sqrt((v - e.x) ** 2 + (y - e.y) ** 2);
      k > t || (k < l ? (s = [{ ...d, x: v, y }], l = k) : k === l && s.push({ ...d, x: v, y }));
    }
  }
  if (!s.length)
    return null;
  if (s.length > 1) {
    const u = o.type === "source" ? "target" : "source";
    return s.find((c) => c.type === u) ?? s[0];
  }
  return s[0];
}
function ca(e, {
  handle: t,
  connectionMode: n,
  fromNodeId: o,
  fromHandleId: i,
  fromType: r,
  doc: s,
  lib: l,
  flowId: a,
  isValidConnection: u = oy
}, c, d, v, y) {
  const k = r === "target", C = t ? s.querySelector(`.${l}-flow__handle[data-id="${a}-${t?.nodeId}-${t?.id}-${t?.type}"]`) : null, { x: I, y: $ } = Vt(e), V = s.elementFromPoint(I, $), S = V?.classList.contains(`${l}-flow__handle`) ? V : C, N = {
    handleDomNode: S,
    isValid: !1,
    connection: null,
    toHandle: null
  };
  if (S) {
    const Y = Ic(void 0, S), Z = S.getAttribute("data-nodeid"), q = S.getAttribute("data-handleid"), X = S.classList.contains("connectable"), oe = S.classList.contains("connectableend");
    if (!Z || !Y)
      return N;
    const J = {
      source: k ? Z : o,
      sourceHandle: k ? q : i,
      target: k ? o : Z,
      targetHandle: k ? i : q
    };
    N.connection = J;
    const P = X && oe && (n === vn.Strict ? k && Y === "source" || !k && Y === "target" : Z !== o || q !== i);
    N.isValid = P && u(J, {
      nodes: d,
      edges: c,
      sourceNode: v(J.source),
      targetNode: v(J.target)
    }), N.toHandle = $c(Z, Y, q, y, n, !0);
  }
  return N;
}
function Ic(e, t) {
  return e || (t?.classList.contains("target") ? "target" : t?.classList.contains("source") ? "source" : null);
}
function ly(e, t) {
  let n = null;
  return t ? n = "valid" : e && !t && (n = "invalid"), n;
}
function ay(e, t) {
  let n = null;
  return t ? n = !0 : e && !t && (n = !1), n;
}
function $c(e, t, n, o, i, r = !1) {
  var s, l, a;
  const u = o.get(e);
  if (!u)
    return null;
  const c = i === vn.Strict ? (s = u.handleBounds) == null ? void 0 : s[t] : [...((l = u.handleBounds) == null ? void 0 : l.source) ?? [], ...((a = u.handleBounds) == null ? void 0 : a.target) ?? []], d = (n ? c?.find((v) => v.id === n) : c?.[0]) ?? null;
  return d && r ? { ...d, ...oo(u, d, d.position, !0) } : d;
}
const is = {
  [he.Left]: he.Right,
  [he.Right]: he.Left,
  [he.Top]: he.Bottom,
  [he.Bottom]: he.Top
}, uy = ["production", "prod"];
function Ko(e, ...t) {
  Pc() && console.warn(`[Vue Flow]: ${e}`, ...t);
}
function Pc() {
  return !uy.includes("production");
}
function da(e, t, n, o, i) {
  const r = t.querySelectorAll(`.vue-flow__handle.${e}`);
  return r?.length ? Array.from(r).map((s) => {
    const l = s.getBoundingClientRect();
    return {
      id: s.getAttribute("data-handleid"),
      type: e,
      nodeId: i,
      position: s.getAttribute("data-handlepos"),
      x: (l.left - n.left) / o,
      y: (l.top - n.top) / o,
      ...lr(s)
    };
  }) : null;
}
function rs(e, t, n, o, i, r = !1, s) {
  i.value = !1, e.selected ? (r || e.selected && t) && (o([e]), xt(() => {
    s.blur();
  })) : n([e]);
}
function Ke(e) {
  return typeof se(e) < "u";
}
function cy(e, t, n, o) {
  if (!e || !e.source || !e.target)
    return n(new Qe(je.EDGE_INVALID, e?.id ?? "[ID UNKNOWN]")), !1;
  let i;
  return mn(e) ? i = e : i = {
    ...e,
    id: xc(e)
  }, i = wc(i, void 0, o), Um(i, t) ? !1 : i;
}
function dy(e, t, n, o, i) {
  if (!t.source || !t.target)
    return i(new Qe(je.EDGE_INVALID, e.id)), !1;
  if (!n)
    return i(new Qe(je.EDGE_NOT_FOUND, e.id)), !1;
  const { id: r, ...s } = e;
  return {
    ...s,
    id: o ? xc(t) : r,
    source: t.source,
    target: t.target,
    sourceHandle: t.sourceHandle,
    targetHandle: t.targetHandle
  };
}
function fa(e, t, n) {
  const o = {}, i = [];
  for (let r = 0; r < e.length; ++r) {
    const s = e[r];
    if (!In(s)) {
      n(
        new Qe(je.NODE_INVALID, s?.id) || `[ID UNKNOWN|INDEX ${r}]`
      );
      continue;
    }
    const l = Hm(s, t(s.id), s.parentNode);
    s.parentNode && (o[s.parentNode] = !0), i[r] = l;
  }
  for (const r of i) {
    const s = t(r.parentNode) || i.find((l) => l.id === r.parentNode);
    r.parentNode && !s && n(new Qe(je.NODE_MISSING_PARENT, r.id, r.parentNode)), (r.parentNode || o[r.id]) && (o[r.id] && (r.isParent = !0), s && (s.isParent = !0));
  }
  return i;
}
function ha(e, t, n, o, i, r) {
  let s = i;
  const l = o.get(s) || /* @__PURE__ */ new Map();
  o.set(s, l.set(n, t)), s = `${i}-${e}`;
  const a = o.get(s) || /* @__PURE__ */ new Map();
  if (o.set(s, a.set(n, t)), r) {
    s = `${i}-${e}-${r}`;
    const u = o.get(s) || /* @__PURE__ */ new Map();
    o.set(s, u.set(n, t));
  }
}
function Pr(e, t, n) {
  e.clear();
  for (const o of n) {
    const { source: i, target: r, sourceHandle: s = null, targetHandle: l = null } = o, a = { edgeId: o.id, source: i, target: r, sourceHandle: s, targetHandle: l }, u = `${i}-${s}--${r}-${l}`, c = `${r}-${l}--${i}-${s}`;
    ha("source", a, c, e, i, s), ha("target", a, u, e, r, l);
  }
}
function pa(e, t) {
  if (e.size !== t.size)
    return !1;
  for (const n of e)
    if (!t.has(n))
      return !1;
  return !0;
}
function Ar(e, t, n, o, i, r, s, l) {
  const a = [];
  for (const u of e) {
    const c = mn(u) ? u : cy(u, l, i, r);
    if (!c)
      continue;
    const d = n(c.source), v = n(c.target);
    if (!d || !v) {
      i(new Qe(je.EDGE_SOURCE_TARGET_MISSING, c.id, c.source, c.target));
      continue;
    }
    if (!d) {
      i(new Qe(je.EDGE_SOURCE_MISSING, c.id, c.source));
      continue;
    }
    if (!v) {
      i(new Qe(je.EDGE_TARGET_MISSING, c.id, c.target));
      continue;
    }
    if (t && !t(c, {
      edges: l,
      nodes: s,
      sourceNode: d,
      targetNode: v
    })) {
      i(new Qe(je.EDGE_INVALID, c.id));
      continue;
    }
    const y = o(c.id);
    a.push({
      ...wc(c, y, r),
      sourceNode: d,
      targetNode: v
    });
  }
  return a;
}
const ga = /* @__PURE__ */ Symbol("vueFlow"), Ac = /* @__PURE__ */ Symbol("nodeId"), Dc = /* @__PURE__ */ Symbol("nodeRef"), fy = /* @__PURE__ */ Symbol("edgeId"), hy = /* @__PURE__ */ Symbol("edgeRef"), ur = /* @__PURE__ */ Symbol("slots");
function Oc(e) {
  const {
    vueFlowRef: t,
    snapToGrid: n,
    snapGrid: o,
    noDragClassName: i,
    nodeLookup: r,
    nodeExtent: s,
    nodeDragThreshold: l,
    viewport: a,
    autoPanOnNodeDrag: u,
    autoPanSpeed: c,
    nodesDraggable: d,
    panBy: v,
    findNode: y,
    multiSelectionActive: k,
    nodesSelectionActive: C,
    selectNodesOnDrag: I,
    removeSelectedElements: $,
    addSelectedNodes: V,
    updateNodePositions: S,
    emits: N
  } = Le(), { onStart: Y, onDrag: Z, onStop: q, onClick: X, el: oe, disabled: J, id: W, selectable: P, dragHandle: ce } = e, T = pn(!1);
  let G = [], D, L = null, F = { x: void 0, y: void 0 }, Q = { x: 0, y: 0 }, ee = null, ie = !1, le = !1, we = 0, Se = !1;
  const ae = vy(), re = ({ x: g, y: x }) => {
    F = { x: g, y: x };
    let h = !1;
    if (G = G.map((p) => {
      const f = { x: g - p.distance.x, y: x - p.distance.y }, { computedPosition: _ } = Ds(
        p,
        n.value ? ar(f, o.value) : f,
        N.error,
        s.value,
        p.parentNode ? y(p.parentNode) : void 0
      );
      return h = h || p.position.x !== _.x || p.position.y !== _.y, p.position = _, p;
    }), le = le || h, !!h && (S(G, !0, !0), T.value = !0, ee)) {
      const [p, f] = Ir({
        id: W,
        dragItems: G,
        findNode: y
      });
      Z({ event: ee, node: p, nodes: f });
    }
  }, de = () => {
    if (!L)
      return;
    const [g, x] = Tc(Q, L, c.value);
    if (g !== 0 || x !== 0) {
      const h = {
        x: (F.x ?? 0) - g / a.value.zoom,
        y: (F.y ?? 0) - x / a.value.zoom
      };
      v({ x: g, y: x }) && re(h);
    }
    we = requestAnimationFrame(de);
  }, ke = (g, x) => {
    ie = !0;
    const h = y(W);
    !I.value && !k.value && h && (h.selected || $()), h && Te(P) && I.value && rs(
      h,
      k.value,
      V,
      $,
      C,
      !1,
      x
    );
    const p = ae(g.sourceEvent);
    if (F = p, G = jm(r.value, d.value, p, W), G.length) {
      const [f, _] = Ir({
        id: W,
        dragItems: G,
        findNode: y
      });
      Y({ event: g.sourceEvent, node: f, nodes: _ });
    }
  }, $e = (g, x) => {
    var h;
    g.sourceEvent.type === "touchmove" && g.sourceEvent.touches.length > 1 || (le = !1, l.value === 0 && ke(g, x), F = ae(g.sourceEvent), L = ((h = t.value) == null ? void 0 : h.getBoundingClientRect()) || null, Q = Vt(g.sourceEvent, L));
  }, me = (g, x) => {
    const h = ae(g.sourceEvent);
    if (!Se && ie && u.value && (Se = !0, de()), !ie) {
      const p = h.xSnapped - (F.x ?? 0), f = h.ySnapped - (F.y ?? 0);
      Math.sqrt(p * p + f * f) > l.value && ke(g, x);
    }
    (F.x !== h.xSnapped || F.y !== h.ySnapped) && G.length && ie && (ee = g.sourceEvent, Q = Vt(g.sourceEvent, L), re(h));
  }, ge = (g) => {
    let x = !1;
    if (!ie && !T.value && !k.value) {
      const h = g.sourceEvent, p = ae(h), f = p.xSnapped - (F.x ?? 0), _ = p.ySnapped - (F.y ?? 0), b = Math.sqrt(f * f + _ * _);
      b !== 0 && b <= l.value && (X?.(h), x = !0);
    }
    if (G.length && !x) {
      le && (S(G, !1, !1), le = !1);
      const [h, p] = Ir({
        id: W,
        dragItems: G,
        findNode: y
      });
      q({ event: g.sourceEvent, node: h, nodes: p });
    }
    G = [], T.value = !1, Se = !1, ie = !1, F = { x: void 0, y: void 0 }, cancelAnimationFrame(we);
  };
  return Me([() => Te(J), oe], ([g, x], h, p) => {
    if (x) {
      const f = Et(x);
      g || (D = zg().on("start", (_) => $e(_, x)).on("drag", (_) => me(_, x)).on("end", (_) => ge(_)).filter((_) => {
        const b = _.target, B = Te(ce);
        return !_.button && (!i.value || !la(b, `.${i.value}`, x) && (!B || la(b, B, x)));
      }), f.call(D)), p(() => {
        f.on(".drag", null), D && (D.on("start", null), D.on("drag", null), D.on("end", null));
      });
    }
  }), T;
}
function py() {
  return {
    doubleClick: ue(),
    click: ue(),
    mouseEnter: ue(),
    mouseMove: ue(),
    mouseLeave: ue(),
    contextMenu: ue(),
    updateStart: ue(),
    update: ue(),
    updateEnd: ue()
  };
}
function gy(e, t) {
  const n = py();
  return n.doubleClick.on((o) => {
    var i, r;
    t.edgeDoubleClick(o), (r = (i = e.events) == null ? void 0 : i.doubleClick) == null || r.call(i, o);
  }), n.click.on((o) => {
    var i, r;
    t.edgeClick(o), (r = (i = e.events) == null ? void 0 : i.click) == null || r.call(i, o);
  }), n.mouseEnter.on((o) => {
    var i, r;
    t.edgeMouseEnter(o), (r = (i = e.events) == null ? void 0 : i.mouseEnter) == null || r.call(i, o);
  }), n.mouseMove.on((o) => {
    var i, r;
    t.edgeMouseMove(o), (r = (i = e.events) == null ? void 0 : i.mouseMove) == null || r.call(i, o);
  }), n.mouseLeave.on((o) => {
    var i, r;
    t.edgeMouseLeave(o), (r = (i = e.events) == null ? void 0 : i.mouseLeave) == null || r.call(i, o);
  }), n.contextMenu.on((o) => {
    var i, r;
    t.edgeContextMenu(o), (r = (i = e.events) == null ? void 0 : i.contextMenu) == null || r.call(i, o);
  }), n.updateStart.on((o) => {
    var i, r;
    t.edgeUpdateStart(o), (r = (i = e.events) == null ? void 0 : i.updateStart) == null || r.call(i, o);
  }), n.update.on((o) => {
    var i, r;
    t.edgeUpdate(o), (r = (i = e.events) == null ? void 0 : i.update) == null || r.call(i, o);
  }), n.updateEnd.on((o) => {
    var i, r;
    t.edgeUpdateEnd(o), (r = (i = e.events) == null ? void 0 : i.updateEnd) == null || r.call(i, o);
  }), Object.entries(n).reduce(
    (o, [i, r]) => (o.emit[i] = r.trigger, o.on[i] = r.on, o),
    { emit: {}, on: {} }
  );
}
function vy() {
  const { viewport: e, snapGrid: t, snapToGrid: n, vueFlowRef: o } = Le();
  return (i) => {
    var r;
    const s = ((r = o.value) == null ? void 0 : r.getBoundingClientRect()) ?? { left: 0, top: 0 }, l = ty(i) ? i.sourceEvent : i, { x: a, y: u } = Vt(l, s), c = zo({ x: a, y: u }, e.value), { x: d, y: v } = n.value ? ar(c, t.value) : c;
    return {
      xSnapped: d,
      ySnapped: v,
      ...c
    };
  };
}
function ai() {
  return !0;
}
function Rc({
  handleId: e,
  nodeId: t,
  type: n,
  isValidConnection: o,
  edgeUpdaterType: i,
  onEdgeUpdate: r,
  onEdgeUpdateEnd: s
}) {
  const {
    id: l,
    vueFlowRef: a,
    connectionMode: u,
    connectionRadius: c,
    connectOnClick: d,
    connectionClickStartHandle: v,
    nodesConnectable: y,
    autoPanOnConnect: k,
    autoPanSpeed: C,
    findNode: I,
    panBy: $,
    startConnection: V,
    updateConnection: S,
    endConnection: N,
    emits: Y,
    viewport: Z,
    edges: q,
    nodes: X,
    isValidConnection: oe,
    nodeLookup: J
  } = Le();
  let W = null, P = !1, ce = null;
  function T(D) {
    var L;
    const F = Te(n) === "target", Q = Os(D), ee = Jl(D.target), ie = D.currentTarget;
    if (ie && (Q && D.button === 0 || !Q)) {
      let le = function(U) {
        h = Vt(U, ge), re = sy(
          zo(h, Z.value, !1, [1, 1]),
          c.value,
          J.value,
          _
        ), p || (f(), p = !0);
        const H = ca(
          U,
          {
            handle: re,
            connectionMode: u.value,
            fromNodeId: Te(t),
            fromHandleId: Te(e),
            fromType: F ? "target" : "source",
            isValidConnection: ae,
            doc: ee,
            lib: "vue",
            flowId: l,
            nodeLookup: J.value
          },
          q.value,
          X.value,
          I,
          J.value
        );
        ce = H.handleDomNode, W = H.connection, P = ay(!!re, H.isValid);
        const j = {
          // from stays the same
          ...R,
          isValid: P,
          to: H.toHandle && P ? Bo({ x: H.toHandle.x, y: H.toHandle.y }, Z.value) : h,
          toHandle: H.toHandle,
          toPosition: P && H.toHandle ? H.toHandle.position : is[_.position],
          toNode: H.toHandle ? J.value.get(H.toHandle.nodeId) : null
        };
        if (P && re && R?.toHandle && j.toHandle && R.toHandle.type === j.toHandle.type && R.toHandle.nodeId === j.toHandle.nodeId && R.toHandle.id === j.toHandle.id && R.to.x === j.to.x && R.to.y === j.to.y)
          return;
        const ne = re ?? H.toHandle;
        if (S(
          ne && P ? Bo(
            {
              x: ne.x,
              y: ne.y
            },
            Z.value
          ) : h,
          ne,
          ly(!!ne, P)
        ), R = j, !re && !P && !ce)
          return $r(x);
        W && W.source !== W.target && ce && ($r(x), x = ce, ce.classList.add("connecting", "vue-flow__handle-connecting"), ce.classList.toggle("valid", !!P), ce.classList.toggle("vue-flow__handle-valid", !!P));
      }, we = function(U) {
        "touches" in U && U.touches.length > 0 || ((re || ce) && W && P && (r ? r(U, W) : Y.connect(W)), Y.connectEnd(U), i && s?.(U), $r(x), cancelAnimationFrame(de), N(U), p = !1, P = !1, W = null, ce = null, ee.removeEventListener("mousemove", le), ee.removeEventListener("mouseup", we), ee.removeEventListener("touchmove", le), ee.removeEventListener("touchend", we));
      };
      const Se = I(Te(t));
      let ae = Te(o) || oe.value || ai;
      !ae && Se && (ae = (F ? Se.isValidSourcePos : Se.isValidTargetPos) || ai);
      let re, de = 0;
      const { x: ke, y: $e } = Vt(D), me = Ic(Te(i), ie), ge = (L = a.value) == null ? void 0 : L.getBoundingClientRect();
      if (!ge || !me)
        return;
      const g = $c(Te(t), me, Te(e), J.value, u.value);
      if (!g)
        return;
      let x, h = Vt(D, ge), p = !1;
      const f = () => {
        if (!k.value)
          return;
        const [U, H] = Tc(h, ge, C.value);
        $({ x: U, y: H }), de = requestAnimationFrame(f);
      }, _ = {
        ...g,
        nodeId: Te(t),
        type: me,
        position: g.position
      }, b = J.value.get(Te(t)), O = {
        inProgress: !0,
        isValid: null,
        from: oo(b, _, he.Left, !0),
        fromHandle: _,
        fromPosition: _.position,
        fromNode: b,
        to: h,
        toHandle: null,
        toPosition: is[_.position],
        toNode: null
      };
      V(
        {
          nodeId: Te(t),
          id: Te(e),
          type: me,
          position: ie?.getAttribute("data-handlepos") || he.Top,
          ...h
        },
        {
          x: ke - ge.left,
          y: $e - ge.top
        }
      ), Y.connectStart({ event: D, nodeId: Te(t), handleId: Te(e), handleType: me });
      let R = O;
      ee.addEventListener("mousemove", le), ee.addEventListener("mouseup", we), ee.addEventListener("touchmove", le), ee.addEventListener("touchend", we);
    }
  }
  function G(D) {
    var L, F;
    if (!d.value)
      return;
    const Q = Te(n) === "target";
    if (!v.value) {
      Y.clickConnectStart({ event: D, nodeId: Te(t), handleId: Te(e) }), V(
        {
          nodeId: Te(t),
          type: Te(n),
          id: Te(e),
          position: he.Top,
          ...Vt(D)
        },
        void 0,
        !0
      );
      return;
    }
    let ee = Te(o) || oe.value || ai;
    const ie = I(Te(t));
    if (!ee && ie && (ee = (Q ? ie.isValidSourcePos : ie.isValidTargetPos) || ai), ie && (typeof ie.connectable > "u" ? y.value : ie.connectable) === !1)
      return;
    const le = Jl(D.target), we = ca(
      D,
      {
        handle: {
          nodeId: Te(t),
          id: Te(e),
          type: Te(n),
          position: he.Top,
          ...Vt(D)
        },
        connectionMode: u.value,
        fromNodeId: v.value.nodeId,
        fromHandleId: v.value.id ?? null,
        fromType: v.value.type,
        isValidConnection: ee,
        doc: le,
        lib: "vue",
        flowId: l,
        nodeLookup: J.value
      },
      q.value,
      X.value,
      I,
      J.value
    ), Se = ((L = we.connection) == null ? void 0 : L.source) === ((F = we.connection) == null ? void 0 : F.target);
    we.isValid && we.connection && !Se && Y.connect(we.connection), Y.clickConnectEnd(D), N(D, !0);
  }
  return {
    handlePointerDown: T,
    handleClick: G
  };
}
function my() {
  return zt(Ac, "");
}
function Vc(e) {
  const t = e ?? my() ?? "", n = zt(Dc, ye(null)), { findNode: o, edges: i, emits: r } = Le(), s = o(t);
  return s || r.error(new Qe(je.NODE_NOT_FOUND, t)), {
    id: t,
    nodeEl: n,
    node: s,
    parentNode: ve(() => o(s.parentNode)),
    connectedEdges: ve(() => Nc([s], i.value))
  };
}
function yy() {
  return {
    doubleClick: ue(),
    click: ue(),
    mouseEnter: ue(),
    mouseMove: ue(),
    mouseLeave: ue(),
    contextMenu: ue(),
    dragStart: ue(),
    drag: ue(),
    dragStop: ue()
  };
}
function _y(e, t) {
  const n = yy();
  return n.doubleClick.on((o) => {
    var i, r;
    t.nodeDoubleClick(o), (r = (i = e.events) == null ? void 0 : i.doubleClick) == null || r.call(i, o);
  }), n.click.on((o) => {
    var i, r;
    t.nodeClick(o), (r = (i = e.events) == null ? void 0 : i.click) == null || r.call(i, o);
  }), n.mouseEnter.on((o) => {
    var i, r;
    t.nodeMouseEnter(o), (r = (i = e.events) == null ? void 0 : i.mouseEnter) == null || r.call(i, o);
  }), n.mouseMove.on((o) => {
    var i, r;
    t.nodeMouseMove(o), (r = (i = e.events) == null ? void 0 : i.mouseMove) == null || r.call(i, o);
  }), n.mouseLeave.on((o) => {
    var i, r;
    t.nodeMouseLeave(o), (r = (i = e.events) == null ? void 0 : i.mouseLeave) == null || r.call(i, o);
  }), n.contextMenu.on((o) => {
    var i, r;
    t.nodeContextMenu(o), (r = (i = e.events) == null ? void 0 : i.contextMenu) == null || r.call(i, o);
  }), n.dragStart.on((o) => {
    var i, r;
    t.nodeDragStart(o), (r = (i = e.events) == null ? void 0 : i.dragStart) == null || r.call(i, o);
  }), n.drag.on((o) => {
    var i, r;
    t.nodeDrag(o), (r = (i = e.events) == null ? void 0 : i.drag) == null || r.call(i, o);
  }), n.dragStop.on((o) => {
    var i, r;
    t.nodeDragStop(o), (r = (i = e.events) == null ? void 0 : i.dragStop) == null || r.call(i, o);
  }), Object.entries(n).reduce(
    (o, [i, r]) => (o.emit[i] = r.trigger, o.on[i] = r.on, o),
    { emit: {}, on: {} }
  );
}
function Bc() {
  const { getSelectedNodes: e, nodeExtent: t, updateNodePositions: n, findNode: o, snapGrid: i, snapToGrid: r, nodesDraggable: s, emits: l } = Le();
  return (a, u = !1) => {
    const c = r.value ? i.value[0] : 5, d = r.value ? i.value[1] : 5, v = u ? 4 : 1, y = a.x * c * v, k = a.y * d * v, C = [];
    for (const I of e.value)
      if (I.draggable || s && typeof I.draggable > "u") {
        const $ = { x: I.computedPosition.x + y, y: I.computedPosition.y + k }, { position: V } = Ds(
          I,
          $,
          l.error,
          t.value,
          I.parentNode ? o(I.parentNode) : void 0
        );
        C.push({
          id: I.id,
          position: V,
          from: I.position,
          distance: { x: a.x, y: a.y },
          dimensions: I.dimensions
        });
      }
    n(C, !0, !1);
  };
}
const ui = 0.1, wy = (e) => ((e *= 2) <= 1 ? e * e * e : (e -= 2) * e * e + 2) / 2;
function an() {
  return Ko("Viewport not initialized yet."), Promise.resolve(!1);
}
const by = {
  zoomIn: an,
  zoomOut: an,
  zoomTo: an,
  fitView: an,
  setCenter: an,
  fitBounds: an,
  project: (e) => e,
  screenToFlowCoordinate: (e) => e,
  flowToScreenCoordinate: (e) => e,
  setViewport: an,
  setTransform: an,
  getViewport: () => ({ x: 0, y: 0, zoom: 1 }),
  getTransform: () => ({ x: 0, y: 0, zoom: 1 }),
  viewportInitialized: !1
};
function xy(e) {
  function t(o, i) {
    return new Promise((r) => {
      e.d3Selection && e.d3Zoom ? e.d3Zoom.interpolate(i?.interpolate === "linear" ? Eo : _i).scaleBy(
        Dr(e.d3Selection, i?.duration, i?.ease, () => {
          r(!0);
        }),
        o
      ) : r(!1);
    });
  }
  function n(o, i, r, s) {
    return new Promise((l) => {
      var a;
      const { x: u, y: c } = _c({ x: -o, y: -i }, e.translateExtent), d = no.translate(-u, -c).scale(r);
      e.d3Selection && e.d3Zoom ? (a = e.d3Zoom) == null || a.interpolate(s?.interpolate === "linear" ? Eo : _i).transform(
        Dr(e.d3Selection, s?.duration, s?.ease, () => {
          l(!0);
        }),
        d
      ) : l(!1);
    });
  }
  return ve(() => e.d3Zoom && e.d3Selection && e.dimensions.width && e.dimensions.height ? {
    viewportInitialized: !0,
    // todo: allow passing scale as option
    zoomIn: (i) => t(1.2, i),
    zoomOut: (i) => t(1 / 1.2, i),
    zoomTo: (i, r) => new Promise((s) => {
      e.d3Selection && e.d3Zoom ? e.d3Zoom.interpolate(r?.interpolate === "linear" ? Eo : _i).scaleTo(
        Dr(e.d3Selection, r?.duration, r?.ease, () => {
          s(!0);
        }),
        i
      ) : s(!1);
    }),
    setViewport: (i, r) => n(i.x, i.y, i.zoom, r),
    setTransform: (i, r) => n(i.x, i.y, i.zoom, r),
    getViewport: () => ({
      x: e.viewport.x,
      y: e.viewport.y,
      zoom: e.viewport.zoom
    }),
    getTransform: () => ({
      x: e.viewport.x,
      y: e.viewport.y,
      zoom: e.viewport.zoom
    }),
    fitView: (i = {
      padding: ui,
      includeHiddenNodes: !1,
      duration: 0
    }) => {
      var r, s;
      const l = [];
      for (const v of e.nodes)
        v.dimensions.width && v.dimensions.height && (i?.includeHiddenNodes || !v.hidden) && (!((r = i.nodes) != null && r.length) || (s = i.nodes) != null && s.length && i.nodes.includes(v.id)) && l.push(v);
      if (!l.length)
        return Promise.resolve(!1);
      const a = Ec(l), { x: u, y: c, zoom: d } = Ql(
        a,
        e.dimensions.width,
        e.dimensions.height,
        i.minZoom ?? e.minZoom,
        i.maxZoom ?? e.maxZoom,
        i.padding ?? ui
      );
      return n(u, c, d, i);
    },
    setCenter: (i, r, s) => {
      const l = typeof s?.zoom < "u" ? s.zoom : e.maxZoom, a = e.dimensions.width / 2 - i * l, u = e.dimensions.height / 2 - r * l;
      return n(a, u, l, s);
    },
    fitBounds: (i, r = { padding: ui }) => {
      const { x: s, y: l, zoom: a } = Ql(
        i,
        e.dimensions.width,
        e.dimensions.height,
        e.minZoom,
        e.maxZoom,
        r.padding ?? ui
      );
      return n(s, l, a, r);
    },
    project: (i) => zo(i, e.viewport, e.snapToGrid, e.snapGrid),
    screenToFlowCoordinate: (i) => {
      if (e.vueFlowRef) {
        const { x: r, y: s } = e.vueFlowRef.getBoundingClientRect(), l = {
          x: i.x - r,
          y: i.y - s
        };
        return zo(l, e.viewport, e.snapToGrid, e.snapGrid);
      }
      return { x: 0, y: 0 };
    },
    flowToScreenCoordinate: (i) => {
      if (e.vueFlowRef) {
        const { x: r, y: s } = e.vueFlowRef.getBoundingClientRect(), l = {
          x: i.x + r,
          y: i.y + s
        };
        return Bo(l, e.viewport);
      }
      return { x: 0, y: 0 };
    }
  } : by);
}
function Dr(e, t = 0, n = wy, o = () => {
}) {
  const i = typeof t == "number" && t > 0;
  return i || o(), i ? e.transition().duration(t).ease(n).on("end", o) : e;
}
function Sy(e, t, n) {
  const o = Da(!0);
  return o.run(() => {
    const i = () => {
      o.run(() => {
        let C, I, $ = !!(n.nodes.value.length || n.edges.value.length);
        C = Bn([e.modelValue, () => {
          var V, S;
          return (S = (V = e.modelValue) == null ? void 0 : V.value) == null ? void 0 : S.length;
        }], ([V]) => {
          V && Array.isArray(V) && (I?.pause(), n.setElements(V), !I && !$ && V.length ? $ = !0 : I?.resume());
        }), I = Bn(
          [n.nodes, n.edges, () => n.edges.value.length, () => n.nodes.value.length],
          ([V, S]) => {
            var N;
            (N = e.modelValue) != null && N.value && Array.isArray(e.modelValue.value) && (C?.pause(), e.modelValue.value = [...V, ...S], xt(() => {
              C?.resume();
            }));
          },
          { immediate: $ }
        ), hi(() => {
          C?.stop(), I?.stop();
        });
      });
    }, r = () => {
      o.run(() => {
        let C, I, $ = !!n.nodes.value.length;
        C = Bn([e.nodes, () => {
          var V, S;
          return (S = (V = e.nodes) == null ? void 0 : V.value) == null ? void 0 : S.length;
        }], ([V]) => {
          V && Array.isArray(V) && (I?.pause(), n.setNodes(V), !I && !$ && V.length ? $ = !0 : I?.resume());
        }), I = Bn(
          [n.nodes, () => n.nodes.value.length],
          ([V]) => {
            var S;
            (S = e.nodes) != null && S.value && Array.isArray(e.nodes.value) && (C?.pause(), e.nodes.value = [...V], xt(() => {
              C?.resume();
            }));
          },
          { immediate: $ }
        ), hi(() => {
          C?.stop(), I?.stop();
        });
      });
    }, s = () => {
      o.run(() => {
        let C, I, $ = !!n.edges.value.length;
        C = Bn([e.edges, () => {
          var V, S;
          return (S = (V = e.edges) == null ? void 0 : V.value) == null ? void 0 : S.length;
        }], ([V]) => {
          V && Array.isArray(V) && (I?.pause(), n.setEdges(V), !I && !$ && V.length ? $ = !0 : I?.resume());
        }), I = Bn(
          [n.edges, () => n.edges.value.length],
          ([V]) => {
            var S;
            (S = e.edges) != null && S.value && Array.isArray(e.edges.value) && (C?.pause(), e.edges.value = [...V], xt(() => {
              C?.resume();
            }));
          },
          { immediate: $ }
        ), hi(() => {
          C?.stop(), I?.stop();
        });
      });
    }, l = () => {
      o.run(() => {
        Me(
          () => t.maxZoom,
          () => {
            t.maxZoom && Ke(t.maxZoom) && n.setMaxZoom(t.maxZoom);
          },
          {
            immediate: !0
          }
        );
      });
    }, a = () => {
      o.run(() => {
        Me(
          () => t.minZoom,
          () => {
            t.minZoom && Ke(t.minZoom) && n.setMinZoom(t.minZoom);
          },
          { immediate: !0 }
        );
      });
    }, u = () => {
      o.run(() => {
        Me(
          () => t.translateExtent,
          () => {
            t.translateExtent && Ke(t.translateExtent) && n.setTranslateExtent(t.translateExtent);
          },
          {
            immediate: !0
          }
        );
      });
    }, c = () => {
      o.run(() => {
        Me(
          () => t.nodeExtent,
          () => {
            t.nodeExtent && Ke(t.nodeExtent) && n.setNodeExtent(t.nodeExtent);
          },
          {
            immediate: !0
          }
        );
      });
    }, d = () => {
      o.run(() => {
        Me(
          () => t.applyDefault,
          () => {
            Ke(t.applyDefault) && (n.applyDefault.value = t.applyDefault);
          },
          {
            immediate: !0
          }
        );
      });
    }, v = () => {
      o.run(() => {
        const C = async (I) => {
          let $ = I;
          typeof t.autoConnect == "function" && ($ = await t.autoConnect(I)), $ !== !1 && n.addEdges([$]);
        };
        Me(
          () => t.autoConnect,
          () => {
            Ke(t.autoConnect) && (n.autoConnect.value = t.autoConnect);
          },
          { immediate: !0 }
        ), Me(
          n.autoConnect,
          (I, $, V) => {
            I ? n.onConnect(C) : n.hooks.value.connect.off(C), V(() => {
              n.hooks.value.connect.off(C);
            });
          },
          { immediate: !0 }
        );
      });
    }, y = () => {
      const C = [
        "id",
        "modelValue",
        "translateExtent",
        "nodeExtent",
        "edges",
        "nodes",
        "maxZoom",
        "minZoom",
        "applyDefault",
        "autoConnect"
      ];
      for (const I of Object.keys(t)) {
        const $ = I;
        if (!C.includes($)) {
          const V = Re(() => t[$]), S = n[$];
          Xe(S) && o.run(() => {
            Me(
              V,
              (N) => {
                Ke(N) && (S.value = N);
              },
              { immediate: !0 }
            );
          });
        }
      }
    };
    i(), r(), s(), a(), l(), u(), c(), d(), v(), y();
  }), () => o.stop();
}
function Ey() {
  return {
    edgesChange: ue(),
    nodesChange: ue(),
    nodeDoubleClick: ue(),
    nodeClick: ue(),
    nodeMouseEnter: ue(),
    nodeMouseMove: ue(),
    nodeMouseLeave: ue(),
    nodeContextMenu: ue(),
    nodeDragStart: ue(),
    nodeDrag: ue(),
    nodeDragStop: ue(),
    nodesInitialized: ue(),
    miniMapNodeClick: ue(),
    miniMapNodeDoubleClick: ue(),
    miniMapNodeMouseEnter: ue(),
    miniMapNodeMouseMove: ue(),
    miniMapNodeMouseLeave: ue(),
    connect: ue(),
    connectStart: ue(),
    connectEnd: ue(),
    clickConnectStart: ue(),
    clickConnectEnd: ue(),
    paneReady: ue(),
    init: ue(),
    move: ue(),
    moveStart: ue(),
    moveEnd: ue(),
    selectionDragStart: ue(),
    selectionDrag: ue(),
    selectionDragStop: ue(),
    selectionContextMenu: ue(),
    selectionStart: ue(),
    selectionEnd: ue(),
    viewportChangeStart: ue(),
    viewportChange: ue(),
    viewportChangeEnd: ue(),
    paneScroll: ue(),
    paneClick: ue(),
    paneContextMenu: ue(),
    paneMouseEnter: ue(),
    paneMouseMove: ue(),
    paneMouseLeave: ue(),
    edgeContextMenu: ue(),
    edgeMouseEnter: ue(),
    edgeMouseMove: ue(),
    edgeMouseLeave: ue(),
    edgeDoubleClick: ue(),
    edgeClick: ue(),
    edgeUpdateStart: ue(),
    edgeUpdate: ue(),
    edgeUpdateEnd: ue(),
    updateNodeInternals: ue(),
    error: ue((e) => Ko(e.message))
  };
}
function Cy(e, t) {
  const n = yn();
  uu(() => {
    for (const [i, r] of Object.entries(t.value)) {
      const s = (l) => {
        e(i, l);
      };
      r.setEmitter(s), Ao(r.removeEmitter), r.setHasEmitListeners(() => o(i)), Ao(r.removeHasEmitListeners);
    }
  });
  function o(i) {
    var r;
    const s = Ny(i);
    return !!((r = n?.vnode.props) == null ? void 0 : r[s]);
  }
}
function Ny(e) {
  const [t, ...n] = e.split(":");
  return `on${t.replace(/(?:^|-)(\w)/g, (i, r) => r.toUpperCase())}${n.length ? `:${n.join(":")}` : ""}`;
}
function zc() {
  return {
    vueFlowRef: null,
    viewportRef: null,
    nodes: [],
    edges: [],
    connectionLookup: /* @__PURE__ */ new Map(),
    nodeTypes: {},
    edgeTypes: {},
    initialized: !1,
    dimensions: {
      width: 0,
      height: 0
    },
    viewport: { x: 0, y: 0, zoom: 1 },
    d3Zoom: null,
    d3Selection: null,
    d3ZoomHandler: null,
    minZoom: 0.5,
    maxZoom: 2,
    translateExtent: [
      [Number.NEGATIVE_INFINITY, Number.NEGATIVE_INFINITY],
      [Number.POSITIVE_INFINITY, Number.POSITIVE_INFINITY]
    ],
    nodeExtent: [
      [Number.NEGATIVE_INFINITY, Number.NEGATIVE_INFINITY],
      [Number.POSITIVE_INFINITY, Number.POSITIVE_INFINITY]
    ],
    selectionMode: As.Full,
    paneDragging: !1,
    preventScrolling: !0,
    zoomOnScroll: !0,
    zoomOnPinch: !0,
    zoomOnDoubleClick: !0,
    panOnScroll: !1,
    panOnScrollSpeed: 0.5,
    panOnScrollMode: Co.Free,
    paneClickDistance: 0,
    panOnDrag: !0,
    edgeUpdaterRadius: 10,
    onlyRenderVisibleElements: !1,
    defaultViewport: { x: 0, y: 0, zoom: 1 },
    nodesSelectionActive: !1,
    userSelectionActive: !1,
    userSelectionRect: null,
    defaultMarkerColor: "#b1b1b7",
    connectionLineStyle: {},
    connectionLineType: null,
    connectionLineOptions: {
      type: Cn.Bezier,
      style: {}
    },
    connectionMode: vn.Loose,
    connectionStartHandle: null,
    connectionEndHandle: null,
    connectionClickStartHandle: null,
    connectionPosition: { x: Number.NaN, y: Number.NaN },
    connectionRadius: 20,
    connectOnClick: !0,
    connectionStatus: null,
    isValidConnection: null,
    snapGrid: [15, 15],
    snapToGrid: !1,
    edgesUpdatable: !1,
    edgesFocusable: !0,
    nodesFocusable: !0,
    nodesConnectable: !0,
    nodesDraggable: !0,
    nodeDragThreshold: 1,
    elementsSelectable: !0,
    selectNodesOnDrag: !0,
    multiSelectionActive: !1,
    selectionKeyCode: "Shift",
    multiSelectionKeyCode: Fi() ? "Meta" : "Control",
    zoomActivationKeyCode: Fi() ? "Meta" : "Control",
    deleteKeyCode: "Backspace",
    panActivationKeyCode: "Space",
    hooks: Ey(),
    applyDefault: !0,
    autoConnect: !1,
    fitViewOnInit: !1,
    fitViewOnInitDone: !1,
    noDragClassName: "nodrag",
    noWheelClassName: "nowheel",
    noPanClassName: "nopan",
    defaultEdgeOptions: void 0,
    elevateEdgesOnSelect: !1,
    elevateNodesOnSelect: !0,
    autoPanOnNodeDrag: !0,
    autoPanOnConnect: !0,
    autoPanSpeed: 15,
    disableKeyboardA11y: !1,
    ariaLiveMessage: ""
  };
}
const ky = [
  "id",
  "vueFlowRef",
  "viewportRef",
  "initialized",
  "modelValue",
  "nodes",
  "edges",
  "maxZoom",
  "minZoom",
  "translateExtent",
  "hooks",
  "defaultEdgeOptions"
];
function Ty(e, t, n) {
  const o = xy(e), i = (h) => {
    const p = h ?? [];
    e.hooks.updateNodeInternals.trigger(p);
  }, r = (h) => Fm(h, e.nodes, e.edges), s = (h) => Lm(h, e.nodes, e.edges), l = (h) => Nc(h, e.edges), a = ({ id: h, type: p, nodeId: f }) => {
    var _;
    const b = h ? `-${p}-${h}` : `-${p}`;
    return Array.from(((_ = e.connectionLookup.get(`${f}${b}`)) == null ? void 0 : _.values()) ?? []);
  }, u = (h) => {
    if (h)
      return t.value.get(h);
  }, c = (h) => {
    if (h)
      return n.value.get(h);
  }, d = (h, p, f) => {
    var _, b;
    const B = [];
    for (const O of h) {
      const R = {
        id: O.id,
        type: "position",
        dragging: f,
        from: O.from
      };
      if (p && (R.position = O.position, O.parentNode)) {
        const U = u(O.parentNode);
        R.position = {
          x: R.position.x - (((_ = U?.computedPosition) == null ? void 0 : _.x) ?? 0),
          y: R.position.y - (((b = U?.computedPosition) == null ? void 0 : b.y) ?? 0)
        };
      }
      B.push(R);
    }
    B?.length && e.hooks.nodesChange.trigger(B);
  }, v = (h) => {
    if (!e.vueFlowRef)
      return;
    const p = e.vueFlowRef.querySelector(".vue-flow__transformationpane");
    if (!p)
      return;
    const f = window.getComputedStyle(p), { m22: _ } = new window.DOMMatrixReadOnly(f.transform), b = [];
    for (const B of h) {
      const O = B, R = u(O.id);
      if (R) {
        const U = lr(O.nodeElement);
        if (!!(U.width && U.height && (R.dimensions.width !== U.width || R.dimensions.height !== U.height || O.forceUpdate))) {
          const j = O.nodeElement.getBoundingClientRect();
          R.dimensions = U, R.handleBounds.source = da("source", O.nodeElement, j, _, R.id), R.handleBounds.target = da("target", O.nodeElement, j, _, R.id), b.push({
            id: R.id,
            type: "dimensions",
            dimensions: U
          });
        }
      }
    }
    !e.fitViewOnInitDone && e.fitViewOnInit && o.value.fitView().then(() => {
      e.fitViewOnInitDone = !0;
    }), b.length && e.hooks.nodesChange.trigger(b);
  }, y = (h, p) => {
    const f = /* @__PURE__ */ new Set(), _ = /* @__PURE__ */ new Set();
    for (const O of h)
      In(O) ? f.add(O.id) : mn(O) && _.add(O.id);
    const b = fn(t.value, f, !0), B = fn(n.value, _);
    if (e.multiSelectionActive) {
      for (const O of f)
        b.push(un(O, p));
      for (const O of _)
        B.push(un(O, p));
    }
    b.length && e.hooks.nodesChange.trigger(b), B.length && e.hooks.edgesChange.trigger(B);
  }, k = (h) => {
    if (e.multiSelectionActive) {
      const p = h.map((f) => un(f.id, !0));
      e.hooks.nodesChange.trigger(p);
      return;
    }
    e.hooks.nodesChange.trigger(fn(t.value, new Set(h.map((p) => p.id)), !0)), e.hooks.edgesChange.trigger(fn(n.value));
  }, C = (h) => {
    if (e.multiSelectionActive) {
      const p = h.map((f) => un(f.id, !0));
      e.hooks.edgesChange.trigger(p);
      return;
    }
    e.hooks.edgesChange.trigger(fn(n.value, new Set(h.map((p) => p.id)))), e.hooks.nodesChange.trigger(fn(t.value, /* @__PURE__ */ new Set(), !0));
  }, I = (h) => {
    y(h, !0);
  }, $ = (h) => {
    const f = (h || e.nodes).map((_) => (_.selected = !1, un(_.id, !1)));
    e.hooks.nodesChange.trigger(f);
  }, V = (h) => {
    const f = (h || e.edges).map((_) => (_.selected = !1, un(_.id, !1)));
    e.hooks.edgesChange.trigger(f);
  }, S = (h) => {
    if (!h || !h.length)
      return y([], !1);
    const p = h.reduce(
      (f, _) => {
        const b = un(_.id, !1);
        return In(_) ? f.nodes.push(b) : f.edges.push(b), f;
      },
      { nodes: [], edges: [] }
    );
    p.nodes.length && e.hooks.nodesChange.trigger(p.nodes), p.edges.length && e.hooks.edgesChange.trigger(p.edges);
  }, N = (h) => {
    var p;
    (p = e.d3Zoom) == null || p.scaleExtent([h, e.maxZoom]), e.minZoom = h;
  }, Y = (h) => {
    var p;
    (p = e.d3Zoom) == null || p.scaleExtent([e.minZoom, h]), e.maxZoom = h;
  }, Z = (h) => {
    var p;
    (p = e.d3Zoom) == null || p.translateExtent(h), e.translateExtent = h;
  }, q = (h) => {
    e.nodeExtent = h, i();
  }, X = (h) => {
    var p;
    (p = e.d3Zoom) == null || p.clickDistance(h);
  }, oe = (h) => {
    e.nodesDraggable = h, e.nodesConnectable = h, e.elementsSelectable = h;
  }, J = (h) => {
    const p = h instanceof Function ? h(e.nodes) : h;
    !e.initialized && !p.length || (e.nodes = fa(p, u, e.hooks.error.trigger));
  }, W = (h) => {
    const p = h instanceof Function ? h(e.edges) : h;
    if (!e.initialized && !p.length)
      return;
    const f = Ar(
      p,
      e.isValidConnection,
      u,
      c,
      e.hooks.error.trigger,
      e.defaultEdgeOptions,
      e.nodes,
      e.edges
    );
    Pr(e.connectionLookup, n.value, f), e.edges = f;
  }, P = (h) => {
    const p = h instanceof Function ? h([...e.nodes, ...e.edges]) : h;
    !e.initialized && !p.length || (J(p.filter(In)), W(p.filter(mn)));
  }, ce = (h) => {
    let p = h instanceof Function ? h(e.nodes) : h;
    p = Array.isArray(p) ? p : [p];
    const f = fa(p, u, e.hooks.error.trigger), _ = [];
    for (const b of f)
      _.push(oa(b));
    _.length && e.hooks.nodesChange.trigger(_);
  }, T = (h) => {
    let p = h instanceof Function ? h(e.edges) : h;
    p = Array.isArray(p) ? p : [p];
    const f = Ar(
      p,
      e.isValidConnection,
      u,
      c,
      e.hooks.error.trigger,
      e.defaultEdgeOptions,
      e.nodes,
      e.edges
    ), _ = [];
    for (const b of f)
      _.push(oa(b));
    _.length && e.hooks.edgesChange.trigger(_);
  }, G = (h, p = !0, f = !1) => {
    const _ = h instanceof Function ? h(e.nodes) : h, b = Array.isArray(_) ? _ : [_], B = [], O = [];
    function R(H) {
      const j = l(H);
      for (const ne of j)
        (!Ke(ne.deletable) || ne.deletable) && O.push(ra(ne.id, ne.source, ne.target, ne.sourceHandle, ne.targetHandle));
    }
    function U(H) {
      const j = [];
      for (const ne of e.nodes)
        ne.parentNode === H && j.push(ne);
      if (j.length) {
        for (const ne of j)
          B.push(ia(ne.id));
        p && R(j);
        for (const ne of j)
          U(ne.id);
      }
    }
    for (const H of b) {
      const j = typeof H == "string" ? u(H) : H;
      j && (Ke(j.deletable) && !j.deletable || (B.push(ia(j.id)), p && R([j]), f && U(j.id)));
    }
    O.length && e.hooks.edgesChange.trigger(O), B.length && e.hooks.nodesChange.trigger(B);
  }, D = (h) => {
    const p = h instanceof Function ? h(e.edges) : h, f = Array.isArray(p) ? p : [p], _ = [];
    for (const b of f) {
      const B = typeof b == "string" ? c(b) : b;
      B && (Ke(B.deletable) && !B.deletable || _.push(
        ra(
          typeof b == "string" ? b : b.id,
          B.source,
          B.target,
          B.sourceHandle,
          B.targetHandle
        )
      ));
    }
    e.hooks.edgesChange.trigger(_);
  }, L = (h, p, f = !0) => {
    const _ = c(h.id);
    if (!_)
      return !1;
    const b = e.edges.indexOf(_), B = dy(h, p, _, f, e.hooks.error.trigger);
    if (B) {
      const [O] = Ar(
        [B],
        e.isValidConnection,
        u,
        c,
        e.hooks.error.trigger,
        e.defaultEdgeOptions,
        e.nodes,
        e.edges
      );
      return e.edges = e.edges.map((R, U) => U === b ? O : R), Pr(e.connectionLookup, n.value, [O]), O;
    }
    return !1;
  }, F = (h, p, f = { replace: !1 }) => {
    const _ = c(h);
    if (!_)
      return;
    const b = typeof p == "function" ? p(_) : p;
    _.data = f.replace ? b : { ..._.data, ...b };
  }, Q = (h) => na(h, e.nodes), ee = (h) => {
    const p = na(h, e.edges);
    return Pr(e.connectionLookup, n.value, p), p;
  }, ie = (h, p, f = { replace: !1 }) => {
    const _ = u(h);
    if (!_)
      return;
    const b = typeof p == "function" ? p(_) : p;
    f.replace ? e.nodes.splice(e.nodes.indexOf(_), 1, b) : Object.assign(_, b);
  }, le = (h, p, f = { replace: !1 }) => {
    const _ = u(h);
    if (!_)
      return;
    const b = typeof p == "function" ? p(_) : p;
    _.data = f.replace ? b : { ..._.data, ...b };
  }, we = (h, p, f = !1) => {
    f ? e.connectionClickStartHandle = h : e.connectionStartHandle = h, e.connectionEndHandle = null, e.connectionStatus = null, p && (e.connectionPosition = p);
  }, Se = (h, p = null, f = null) => {
    e.connectionStartHandle && (e.connectionPosition = h, e.connectionEndHandle = p, e.connectionStatus = f);
  }, ae = (h, p) => {
    e.connectionPosition = { x: Number.NaN, y: Number.NaN }, e.connectionEndHandle = null, e.connectionStatus = null, p ? e.connectionClickStartHandle = null : e.connectionStartHandle = null;
  }, re = (h) => {
    const p = zm(h), f = p ? null : go(h) ? h : u(h.id);
    return !p && !f ? [null, null, p] : [p ? h : Hi(f), f, p];
  }, de = (h, p = !0, f = e.nodes) => {
    const [_, b, B] = re(h);
    if (!_)
      return [];
    const O = [];
    for (const R of f || e.nodes) {
      if (!B && (R.id === b.id || !R.computedPosition))
        continue;
      const U = Hi(R), H = Li(U, _);
      (p && H > 0 || H >= U.width * U.height || H >= Number(_.width) * Number(_.height)) && O.push(R);
    }
    return O;
  }, ke = (h, p, f = !0) => {
    const [_] = re(h);
    if (!_)
      return !1;
    const b = Li(_, p);
    return f && b > 0 || b >= Number(_.width) * Number(_.height);
  }, $e = (h) => {
    const { viewport: p, dimensions: f, d3Zoom: _, d3Selection: b, translateExtent: B } = e;
    if (!_ || !b || !h.x && !h.y)
      return !1;
    const O = no.translate(p.x + h.x, p.y + h.y).scale(p.zoom), R = [
      [0, 0],
      [f.width, f.height]
    ], U = _.constrain()(O, R, B), H = e.viewport.x !== U.x || e.viewport.y !== U.y || e.viewport.zoom !== U.k;
    return _.transform(b, U), H;
  }, me = (h) => {
    const p = h instanceof Function ? h(e) : h, f = [
      "d3Zoom",
      "d3Selection",
      "d3ZoomHandler",
      "viewportRef",
      "vueFlowRef",
      "dimensions",
      "hooks"
    ];
    Ke(p.defaultEdgeOptions) && (e.defaultEdgeOptions = p.defaultEdgeOptions);
    const _ = p.modelValue || p.nodes || p.edges ? [] : void 0;
    _ && (p.modelValue && _.push(...p.modelValue), p.nodes && _.push(...p.nodes), p.edges && _.push(...p.edges), P(_));
    const b = () => {
      Ke(p.maxZoom) && Y(p.maxZoom), Ke(p.minZoom) && N(p.minZoom), Ke(p.translateExtent) && Z(p.translateExtent);
    };
    for (const B of Object.keys(p)) {
      const O = B, R = p[O];
      ![...ky, ...f].includes(O) && Ke(R) && (e[O] = R);
    }
    Xr(() => e.d3Zoom).not.toBeNull().then(b), e.initialized || (e.initialized = !0);
  };
  return {
    updateNodePositions: d,
    updateNodeDimensions: v,
    setElements: P,
    setNodes: J,
    setEdges: W,
    addNodes: ce,
    addEdges: T,
    removeNodes: G,
    removeEdges: D,
    findNode: u,
    findEdge: c,
    updateEdge: L,
    updateEdgeData: F,
    updateNode: ie,
    updateNodeData: le,
    applyEdgeChanges: ee,
    applyNodeChanges: Q,
    addSelectedElements: I,
    addSelectedNodes: k,
    addSelectedEdges: C,
    setMinZoom: N,
    setMaxZoom: Y,
    setTranslateExtent: Z,
    setNodeExtent: q,
    setPaneClickDistance: X,
    removeSelectedElements: S,
    removeSelectedNodes: $,
    removeSelectedEdges: V,
    startConnection: we,
    updateConnection: Se,
    endConnection: ae,
    setInteractive: oe,
    setState: me,
    getIntersectingNodes: de,
    getIncomers: r,
    getOutgoers: s,
    getConnectedEdges: l,
    getHandleConnections: a,
    isNodeIntersecting: ke,
    panBy: $e,
    fitView: (h) => o.value.fitView(h),
    zoomIn: (h) => o.value.zoomIn(h),
    zoomOut: (h) => o.value.zoomOut(h),
    zoomTo: (h, p) => o.value.zoomTo(h, p),
    setViewport: (h, p) => o.value.setViewport(h, p),
    setTransform: (h, p) => o.value.setTransform(h, p),
    getViewport: () => o.value.getViewport(),
    getTransform: () => o.value.getTransform(),
    setCenter: (h, p, f) => o.value.setCenter(h, p, f),
    fitBounds: (h, p) => o.value.fitBounds(h, p),
    project: (h) => o.value.project(h),
    screenToFlowCoordinate: (h) => o.value.screenToFlowCoordinate(h),
    flowToScreenCoordinate: (h) => o.value.flowToScreenCoordinate(h),
    toObject: () => {
      const h = [], p = [];
      for (const f of e.nodes) {
        const {
          computedPosition: _,
          handleBounds: b,
          selected: B,
          dimensions: O,
          isParent: R,
          resizing: U,
          dragging: H,
          events: j,
          ...ne
        } = f;
        h.push(ne);
      }
      for (const f of e.edges) {
        const { selected: _, sourceNode: b, targetNode: B, events: O, ...R } = f;
        p.push(R);
      }
      return JSON.parse(
        JSON.stringify({
          nodes: h,
          edges: p,
          position: [e.viewport.x, e.viewport.y],
          zoom: e.viewport.zoom,
          viewport: e.viewport
        })
      );
    },
    fromObject: (h) => new Promise((p) => {
      const { nodes: f, edges: _, position: b, zoom: B, viewport: O } = h;
      f && J(f), _ && W(_);
      const [R, U] = O?.x && O?.y ? [O.x, O.y] : b ?? [null, null];
      if (R && U) {
        const H = O?.zoom || B || e.viewport.zoom;
        return Xr(() => o.value.viewportInitialized).toBe(!0).then(() => {
          o.value.setViewport({
            x: R,
            y: U,
            zoom: H
          }).then(() => {
            p(!0);
          });
        });
      } else
        p(!0);
    }),
    updateNodeInternals: i,
    viewportHelper: o,
    $reset: () => {
      const h = zc();
      if (e.edges = [], e.nodes = [], e.d3Zoom && e.d3Selection) {
        const p = no.translate(h.defaultViewport.x ?? 0, h.defaultViewport.y ?? 0).scale(Dn(h.defaultViewport.zoom ?? 1, h.minZoom, h.maxZoom)), f = e.viewportRef.getBoundingClientRect(), _ = [
          [0, 0],
          [f.width, f.height]
        ], b = e.d3Zoom.constrain()(p, _, h.translateExtent);
        e.d3Zoom.transform(e.d3Selection, b);
      }
      me(h);
    },
    $destroy: () => {
    }
  };
}
const My = ["data-id", "data-handleid", "data-nodeid", "data-handlepos"], Iy = {
  name: "Handle",
  compatConfig: { MODE: 3 }
}, io = /* @__PURE__ */ He({
  ...Iy,
  props: {
    id: { default: null },
    type: {},
    position: { default: () => he.Top },
    isValidConnection: { type: Function },
    connectable: { type: [Boolean, Number, String, Function], default: void 0 },
    connectableStart: { type: Boolean, default: !0 },
    connectableEnd: { type: Boolean, default: !0 }
  },
  setup(e, { expose: t }) {
    const n = Cf(e, ["position", "connectable", "connectableStart", "connectableEnd", "id"]), o = Re(() => n.type ?? "source"), i = Re(() => n.isValidConnection ?? null), {
      id: r,
      connectionStartHandle: s,
      connectionClickStartHandle: l,
      connectionEndHandle: a,
      vueFlowRef: u,
      nodesConnectable: c,
      noDragClassName: d,
      noPanClassName: v
    } = Le(), { id: y, node: k, nodeEl: C, connectedEdges: I } = Vc(), $ = ye(), V = Re(() => typeof e.connectableStart < "u" ? e.connectableStart : !0), S = Re(() => typeof e.connectableEnd < "u" ? e.connectableEnd : !0), N = Re(
      () => {
        var W, P, ce, T, G, D;
        return ((W = s.value) == null ? void 0 : W.nodeId) === y && ((P = s.value) == null ? void 0 : P.id) === e.id && ((ce = s.value) == null ? void 0 : ce.type) === o.value || ((T = a.value) == null ? void 0 : T.nodeId) === y && ((G = a.value) == null ? void 0 : G.id) === e.id && ((D = a.value) == null ? void 0 : D.type) === o.value;
      }
    ), Y = Re(
      () => {
        var W, P, ce;
        return ((W = l.value) == null ? void 0 : W.nodeId) === y && ((P = l.value) == null ? void 0 : P.id) === e.id && ((ce = l.value) == null ? void 0 : ce.type) === o.value;
      }
    ), { handlePointerDown: Z, handleClick: q } = Rc({
      nodeId: y,
      handleId: e.id,
      isValidConnection: i,
      type: o
    }), X = ve(() => typeof e.connectable == "string" && e.connectable === "single" ? !I.value.some((W) => {
      const P = W[`${o.value}Handle`];
      return W[o.value] !== y ? !1 : P ? P === e.id : !0;
    }) : typeof e.connectable == "number" ? I.value.filter((W) => {
      const P = W[`${o.value}Handle`];
      return W[o.value] !== y ? !1 : P ? P === e.id : !0;
    }).length < e.connectable : typeof e.connectable == "function" ? e.connectable(k, I.value) : Ke(e.connectable) ? e.connectable : c.value);
    Ft(() => {
      var W;
      if (!k.dimensions.width || !k.dimensions.height)
        return;
      const P = (W = k.handleBounds[o.value]) == null ? void 0 : W.find((Q) => Q.id === e.id);
      if (!u.value || P)
        return;
      const ce = u.value.querySelector(".vue-flow__transformationpane");
      if (!C.value || !$.value || !ce || !e.id)
        return;
      const T = C.value.getBoundingClientRect(), G = $.value.getBoundingClientRect(), D = window.getComputedStyle(ce), { m22: L } = new window.DOMMatrixReadOnly(D.transform), F = {
        id: e.id,
        position: e.position,
        x: (G.left - T.left) / L,
        y: (G.top - T.top) / L,
        type: o.value,
        nodeId: y,
        ...lr($.value)
      };
      k.handleBounds[o.value] = [...k.handleBounds[o.value] ?? [], F];
    });
    function oe(W) {
      const P = Os(W);
      X.value && V.value && (P && W.button === 0 || !P) && Z(W);
    }
    function J(W) {
      !y || !l.value && !V.value || X.value && q(W);
    }
    return t({
      handleClick: q,
      handlePointerDown: Z,
      onClick: J,
      onPointerDown: oe
    }), (W, P) => (A(), z("div", {
      ref_key: "handle",
      ref: $,
      "data-id": `${se(r)}-${se(y)}-${e.id}-${o.value}`,
      "data-handleid": e.id,
      "data-nodeid": se(y),
      "data-handlepos": W.position,
      class: Je(["vue-flow__handle", [
        `vue-flow__handle-${W.position}`,
        `vue-flow__handle-${e.id}`,
        se(d),
        se(v),
        o.value,
        {
          connectable: X.value,
          connecting: Y.value,
          connectablestart: V.value,
          connectableend: S.value,
          connectionindicator: X.value && (V.value && !N.value || S.value && N.value)
        }
      ]]),
      onMousedown: oe,
      onTouchstartPassive: oe,
      onClick: J
    }, [
      Ue(W.$slots, "default", { id: W.id })
    ], 42, My));
  }
}), cr = function({
  sourcePosition: e = he.Bottom,
  targetPosition: t = he.Top,
  label: n,
  connectable: o = !0,
  isValidTargetPos: i,
  isValidSourcePos: r,
  data: s
}) {
  const l = s.label ?? n;
  return [
    Oe(io, { type: "target", position: t, connectable: o, isValidConnection: i }),
    typeof l != "string" && l ? Oe(l) : Oe(pe, [l]),
    Oe(io, { type: "source", position: e, connectable: o, isValidConnection: r })
  ];
};
cr.props = ["sourcePosition", "targetPosition", "label", "isValidTargetPos", "isValidSourcePos", "connectable", "data"];
cr.inheritAttrs = !1;
cr.compatConfig = { MODE: 3 };
const $y = cr, dr = function({
  targetPosition: e = he.Top,
  label: t,
  connectable: n = !0,
  isValidTargetPos: o,
  data: i
}) {
  const r = i.label ?? t;
  return [
    Oe(io, { type: "target", position: e, connectable: n, isValidConnection: o }),
    typeof r != "string" && r ? Oe(r) : Oe(pe, [r])
  ];
};
dr.props = ["targetPosition", "label", "isValidTargetPos", "connectable", "data"];
dr.inheritAttrs = !1;
dr.compatConfig = { MODE: 3 };
const Py = dr, fr = function({
  sourcePosition: e = he.Bottom,
  label: t,
  connectable: n = !0,
  isValidSourcePos: o,
  data: i
}) {
  const r = i.label ?? t;
  return [
    typeof r != "string" && r ? Oe(r) : Oe(pe, [r]),
    Oe(io, { type: "source", position: e, connectable: n, isValidConnection: o })
  ];
};
fr.props = ["sourcePosition", "label", "isValidSourcePos", "connectable", "data"];
fr.inheritAttrs = !1;
fr.compatConfig = { MODE: 3 };
const Ay = fr, Dy = ["transform"], Oy = ["width", "height", "x", "y", "rx", "ry"], Ry = ["y"], Vy = {
  name: "EdgeText",
  compatConfig: { MODE: 3 }
}, By = /* @__PURE__ */ He({
  ...Vy,
  props: {
    x: {},
    y: {},
    label: {},
    labelStyle: { default: () => ({}) },
    labelShowBg: { type: Boolean, default: !0 },
    labelBgStyle: { default: () => ({}) },
    labelBgPadding: { default: () => [2, 4] },
    labelBgBorderRadius: { default: 2 }
  },
  setup(e) {
    const t = ye({ x: 0, y: 0, width: 0, height: 0 }), n = ye(null), o = ve(() => `translate(${e.x - t.value.width / 2} ${e.y - t.value.height / 2})`);
    Ft(i), Me([() => e.x, () => e.y, n, () => e.label], i);
    function i() {
      if (!n.value)
        return;
      const r = n.value.getBBox();
      (r.width !== t.value.width || r.height !== t.value.height) && (t.value = r);
    }
    return (r, s) => (A(), z("g", {
      transform: o.value,
      class: "vue-flow__edge-textwrapper"
    }, [
      r.labelShowBg ? (A(), z("rect", {
        key: 0,
        class: "vue-flow__edge-textbg",
        width: `${t.value.width + 2 * r.labelBgPadding[0]}px`,
        height: `${t.value.height + 2 * r.labelBgPadding[1]}px`,
        x: -r.labelBgPadding[0],
        y: -r.labelBgPadding[1],
        style: ot(r.labelBgStyle),
        rx: r.labelBgBorderRadius,
        ry: r.labelBgBorderRadius
      }, null, 12, Oy)) : fe("", !0),
      E("text", Cs(r.$attrs, {
        ref_key: "el",
        ref: n,
        class: "vue-flow__edge-text",
        y: t.value.height / 2,
        dy: "0.3em",
        style: r.labelStyle
      }), [
        Ue(r.$slots, "default", {}, () => [
          typeof r.label != "string" ? (A(), We(Ln(r.label), { key: 0 })) : (A(), z(pe, { key: 1 }, [
            Ae(te(r.label), 1)
          ], 64))
        ])
      ], 16, Ry)
    ], 8, Dy));
  }
}), zy = ["id", "d", "marker-end", "marker-start"], Hy = ["d", "stroke-width"], Ly = {
  name: "BaseEdge",
  inheritAttrs: !1,
  compatConfig: { MODE: 3 }
}, jo = /* @__PURE__ */ He({
  ...Ly,
  props: {
    id: {},
    labelX: {},
    labelY: {},
    path: {},
    label: {},
    markerStart: {},
    markerEnd: {},
    interactionWidth: { default: 20 },
    labelStyle: {},
    labelShowBg: { type: Boolean },
    labelBgStyle: {},
    labelBgPadding: {},
    labelBgBorderRadius: {}
  },
  setup(e, { expose: t }) {
    const n = ye(null), o = ye(null), i = ye(null), r = Ef();
    return t({
      pathEl: n,
      interactionEl: o,
      labelEl: i
    }), (s, l) => (A(), z(pe, null, [
      E("path", Cs(se(r), {
        id: s.id,
        ref_key: "pathEl",
        ref: n,
        d: s.path,
        class: "vue-flow__edge-path",
        "marker-end": s.markerEnd,
        "marker-start": s.markerStart
      }), null, 16, zy),
      s.interactionWidth ? (A(), z("path", {
        key: 0,
        ref_key: "interactionEl",
        ref: o,
        fill: "none",
        d: s.path,
        "stroke-width": s.interactionWidth,
        "stroke-opacity": 0,
        class: "vue-flow__edge-interaction"
      }, null, 8, Hy)) : fe("", !0),
      s.label && s.labelX && s.labelY ? (A(), We(By, {
        key: 1,
        ref_key: "labelEl",
        ref: i,
        x: s.labelX,
        y: s.labelY,
        label: s.label,
        "label-show-bg": s.labelShowBg,
        "label-bg-style": s.labelBgStyle,
        "label-bg-padding": s.labelBgPadding,
        "label-bg-border-radius": s.labelBgBorderRadius,
        "label-style": s.labelStyle
      }, null, 8, ["x", "y", "label", "label-show-bg", "label-bg-style", "label-bg-padding", "label-bg-border-radius", "label-style"])) : fe("", !0)
    ], 64));
  }
});
function Hc({
  sourceX: e,
  sourceY: t,
  targetX: n,
  targetY: o
}) {
  const i = Math.abs(n - e) / 2, r = n < e ? n + i : n - i, s = Math.abs(o - t) / 2, l = o < t ? o + s : o - s;
  return [r, l, i, s];
}
function Lc({
  sourceX: e,
  sourceY: t,
  targetX: n,
  targetY: o,
  sourceControlX: i,
  sourceControlY: r,
  targetControlX: s,
  targetControlY: l
}) {
  const a = e * 0.125 + i * 0.375 + s * 0.375 + n * 0.125, u = t * 0.125 + r * 0.375 + l * 0.375 + o * 0.125, c = Math.abs(a - e), d = Math.abs(u - t);
  return [a, u, c, d];
}
function ci(e, t) {
  return e >= 0 ? 0.5 * e : t * 25 * Math.sqrt(-e);
}
function va({ pos: e, x1: t, y1: n, x2: o, y2: i, c: r }) {
  let s, l;
  switch (e) {
    case he.Left:
      s = t - ci(t - o, r), l = n;
      break;
    case he.Right:
      s = t + ci(o - t, r), l = n;
      break;
    case he.Top:
      s = t, l = n - ci(n - i, r);
      break;
    case he.Bottom:
      s = t, l = n + ci(i - n, r);
      break;
  }
  return [s, l];
}
function Rs(e) {
  const {
    sourceX: t,
    sourceY: n,
    sourcePosition: o = he.Bottom,
    targetX: i,
    targetY: r,
    targetPosition: s = he.Top,
    curvature: l = 0.25
  } = e, [a, u] = va({
    pos: o,
    x1: t,
    y1: n,
    x2: i,
    y2: r,
    c: l
  }), [c, d] = va({
    pos: s,
    x1: i,
    y1: r,
    x2: t,
    y2: n,
    c: l
  }), [v, y, k, C] = Lc({
    sourceX: t,
    sourceY: n,
    targetX: i,
    targetY: r,
    sourceControlX: a,
    sourceControlY: u,
    targetControlX: c,
    targetControlY: d
  });
  return [
    `M${t},${n} C${a},${u} ${c},${d} ${i},${r}`,
    v,
    y,
    k,
    C
  ];
}
function ma({ pos: e, x1: t, y1: n, x2: o, y2: i }) {
  let r, s;
  switch (e) {
    case he.Left:
    case he.Right:
      r = 0.5 * (t + o), s = n;
      break;
    case he.Top:
    case he.Bottom:
      r = t, s = 0.5 * (n + i);
      break;
  }
  return [r, s];
}
function Fc(e) {
  const {
    sourceX: t,
    sourceY: n,
    sourcePosition: o = he.Bottom,
    targetX: i,
    targetY: r,
    targetPosition: s = he.Top
  } = e, [l, a] = ma({
    pos: o,
    x1: t,
    y1: n,
    x2: i,
    y2: r
  }), [u, c] = ma({
    pos: s,
    x1: i,
    y1: r,
    x2: t,
    y2: n
  }), [d, v, y, k] = Lc({
    sourceX: t,
    sourceY: n,
    targetX: i,
    targetY: r,
    sourceControlX: l,
    sourceControlY: a,
    targetControlX: u,
    targetControlY: c
  });
  return [
    `M${t},${n} C${l},${a} ${u},${c} ${i},${r}`,
    d,
    v,
    y,
    k
  ];
}
const ya = {
  [he.Left]: { x: -1, y: 0 },
  [he.Right]: { x: 1, y: 0 },
  [he.Top]: { x: 0, y: -1 },
  [he.Bottom]: { x: 0, y: 1 }
};
function Fy({
  source: e,
  sourcePosition: t = he.Bottom,
  target: n
}) {
  return t === he.Left || t === he.Right ? e.x < n.x ? { x: 1, y: 0 } : { x: -1, y: 0 } : e.y < n.y ? { x: 0, y: 1 } : { x: 0, y: -1 };
}
function _a(e, t) {
  return Math.sqrt((t.x - e.x) ** 2 + (t.y - e.y) ** 2);
}
function Uy({
  source: e,
  sourcePosition: t = he.Bottom,
  target: n,
  targetPosition: o = he.Top,
  center: i,
  offset: r
}) {
  const s = ya[t], l = ya[o], a = { x: e.x + s.x * r, y: e.y + s.y * r }, u = { x: n.x + l.x * r, y: n.y + l.y * r }, c = Fy({
    source: a,
    sourcePosition: t,
    target: u
  }), d = c.x !== 0 ? "x" : "y", v = c[d];
  let y, k, C;
  const I = { x: 0, y: 0 }, $ = { x: 0, y: 0 }, [V, S, N, Y] = Hc({
    sourceX: e.x,
    sourceY: e.y,
    targetX: n.x,
    targetY: n.y
  });
  if (s[d] * l[d] === -1) {
    k = i.x ?? V, C = i.y ?? S;
    const q = [
      { x: k, y: a.y },
      { x: k, y: u.y }
    ], X = [
      { x: a.x, y: C },
      { x: u.x, y: C }
    ];
    s[d] === v ? y = d === "x" ? q : X : y = d === "x" ? X : q;
  } else {
    const q = [{ x: a.x, y: u.y }], X = [{ x: u.x, y: a.y }];
    if (d === "x" ? y = s.x === v ? X : q : y = s.y === v ? q : X, t === o) {
      const ce = Math.abs(e[d] - n[d]);
      if (ce <= r) {
        const T = Math.min(r - 1, r - ce);
        s[d] === v ? I[d] = (a[d] > e[d] ? -1 : 1) * T : $[d] = (u[d] > n[d] ? -1 : 1) * T;
      }
    }
    if (t !== o) {
      const ce = d === "x" ? "y" : "x", T = s[d] === l[ce], G = a[ce] > u[ce], D = a[ce] < u[ce];
      (s[d] === 1 && (!T && G || T && D) || s[d] !== 1 && (!T && D || T && G)) && (y = d === "x" ? q : X);
    }
    const oe = { x: a.x + I.x, y: a.y + I.y }, J = { x: u.x + $.x, y: u.y + $.y }, W = Math.max(Math.abs(oe.x - y[0].x), Math.abs(J.x - y[0].x)), P = Math.max(Math.abs(oe.y - y[0].y), Math.abs(J.y - y[0].y));
    W >= P ? (k = (oe.x + J.x) / 2, C = y[0].y) : (k = y[0].x, C = (oe.y + J.y) / 2);
  }
  return [[
    e,
    { x: a.x + I.x, y: a.y + I.y },
    ...y,
    { x: u.x + $.x, y: u.y + $.y },
    n
  ], k, C, N, Y];
}
function Gy(e, t, n, o) {
  const i = Math.min(_a(e, t) / 2, _a(t, n) / 2, o), { x: r, y: s } = t;
  if (e.x === r && r === n.x || e.y === s && s === n.y)
    return `L${r} ${s}`;
  if (e.y === s) {
    const u = e.x < n.x ? -1 : 1, c = e.y < n.y ? 1 : -1;
    return `L ${r + i * u},${s}Q ${r},${s} ${r},${s + i * c}`;
  }
  const l = e.x < n.x ? 1 : -1, a = e.y < n.y ? -1 : 1;
  return `L ${r},${s + i * a}Q ${r},${s} ${r + i * l},${s}`;
}
function Lo(e) {
  const {
    sourceX: t,
    sourceY: n,
    sourcePosition: o = he.Bottom,
    targetX: i,
    targetY: r,
    targetPosition: s = he.Top,
    borderRadius: l = 5,
    centerX: a,
    centerY: u,
    offset: c = 20
  } = e, [d, v, y, k, C] = Uy({
    source: { x: t, y: n },
    sourcePosition: o,
    target: { x: i, y: r },
    targetPosition: s,
    center: { x: a, y: u },
    offset: c
  });
  return [d.reduce(($, V, S) => {
    let N;
    return S > 0 && S < d.length - 1 ? N = Gy(d[S - 1], V, d[S + 1], l) : N = `${S === 0 ? "M" : "L"}${V.x} ${V.y}`, $ += N, $;
  }, ""), v, y, k, C];
}
function Yy(e) {
  const { sourceX: t, sourceY: n, targetX: o, targetY: i } = e, [r, s, l, a] = Hc({
    sourceX: t,
    sourceY: n,
    targetX: o,
    targetY: i
  });
  return [`M ${t},${n}L ${o},${i}`, r, s, l, a];
}
const Wy = /* @__PURE__ */ He({
  name: "StraightEdge",
  props: [
    "label",
    "labelStyle",
    "labelShowBg",
    "labelBgStyle",
    "labelBgPadding",
    "labelBgBorderRadius",
    "sourceY",
    "sourceX",
    "targetX",
    "targetY",
    "markerEnd",
    "markerStart",
    "interactionWidth"
  ],
  compatConfig: { MODE: 3 },
  setup(e, { attrs: t }) {
    return () => {
      const [n, o, i] = Yy(e);
      return Oe(jo, {
        path: n,
        labelX: o,
        labelY: i,
        ...t,
        ...e
      });
    };
  }
}), Xy = Wy, Ky = /* @__PURE__ */ He({
  name: "SmoothStepEdge",
  props: [
    "sourcePosition",
    "targetPosition",
    "label",
    "labelStyle",
    "labelShowBg",
    "labelBgStyle",
    "labelBgPadding",
    "labelBgBorderRadius",
    "sourceY",
    "sourceX",
    "targetX",
    "targetY",
    "borderRadius",
    "markerEnd",
    "markerStart",
    "interactionWidth",
    "offset"
  ],
  compatConfig: { MODE: 3 },
  setup(e, { attrs: t }) {
    return () => {
      const [n, o, i] = Lo({
        ...e,
        sourcePosition: e.sourcePosition ?? he.Bottom,
        targetPosition: e.targetPosition ?? he.Top
      });
      return Oe(jo, {
        path: n,
        labelX: o,
        labelY: i,
        ...t,
        ...e
      });
    };
  }
}), Uc = Ky, jy = /* @__PURE__ */ He({
  name: "StepEdge",
  props: [
    "sourcePosition",
    "targetPosition",
    "label",
    "labelStyle",
    "labelShowBg",
    "labelBgStyle",
    "labelBgPadding",
    "labelBgBorderRadius",
    "sourceY",
    "sourceX",
    "targetX",
    "targetY",
    "markerEnd",
    "markerStart",
    "interactionWidth"
  ],
  setup(e, { attrs: t }) {
    return () => Oe(Uc, { ...e, ...t, borderRadius: 0 });
  }
}), Zy = jy, qy = /* @__PURE__ */ He({
  name: "BezierEdge",
  props: [
    "sourcePosition",
    "targetPosition",
    "label",
    "labelStyle",
    "labelShowBg",
    "labelBgStyle",
    "labelBgPadding",
    "labelBgBorderRadius",
    "sourceY",
    "sourceX",
    "targetX",
    "targetY",
    "curvature",
    "markerEnd",
    "markerStart",
    "interactionWidth"
  ],
  compatConfig: { MODE: 3 },
  setup(e, { attrs: t }) {
    return () => {
      const [n, o, i] = Rs({
        ...e,
        sourcePosition: e.sourcePosition ?? he.Bottom,
        targetPosition: e.targetPosition ?? he.Top
      });
      return Oe(jo, {
        path: n,
        labelX: o,
        labelY: i,
        ...t,
        ...e
      });
    };
  }
}), Jy = qy, Qy = /* @__PURE__ */ He({
  name: "SimpleBezierEdge",
  props: [
    "sourcePosition",
    "targetPosition",
    "label",
    "labelStyle",
    "labelShowBg",
    "labelBgStyle",
    "labelBgPadding",
    "labelBgBorderRadius",
    "sourceY",
    "sourceX",
    "targetX",
    "targetY",
    "markerEnd",
    "markerStart",
    "interactionWidth"
  ],
  compatConfig: { MODE: 3 },
  setup(e, { attrs: t }) {
    return () => {
      const [n, o, i] = Fc({
        ...e,
        sourcePosition: e.sourcePosition ?? he.Bottom,
        targetPosition: e.targetPosition ?? he.Top
      });
      return Oe(jo, {
        path: n,
        labelX: o,
        labelY: i,
        ...t,
        ...e
      });
    };
  }
}), e0 = Qy, t0 = {
  input: Ay,
  default: $y,
  output: Py
}, n0 = {
  default: Jy,
  straight: Xy,
  step: Zy,
  smoothstep: Uc,
  simplebezier: e0
};
function o0(e, t, n) {
  const o = ve(() => (C) => t.value.get(C)), i = ve(() => (C) => n.value.get(C)), r = ve(() => {
    const C = {
      ...n0,
      ...e.edgeTypes
    }, I = Object.keys(C);
    for (const $ of e.edges)
      $.type && !I.includes($.type) && (C[$.type] = $.type);
    return C;
  }), s = ve(() => {
    const C = {
      ...t0,
      ...e.nodeTypes
    }, I = Object.keys(C);
    for (const $ of e.nodes)
      $.type && !I.includes($.type) && (C[$.type] = $.type);
    return C;
  }), l = ve(() => e.onlyRenderVisibleElements ? Cc(
    e.nodes,
    {
      x: 0,
      y: 0,
      width: e.dimensions.width,
      height: e.dimensions.height
    },
    e.viewport,
    !0
  ) : e.nodes), a = ve(() => {
    if (e.onlyRenderVisibleElements) {
      const C = [];
      for (const I of e.edges) {
        const $ = t.value.get(I.source), V = t.value.get(I.target);
        Qm({
          sourcePos: $.computedPosition || { x: 0, y: 0 },
          targetPos: V.computedPosition || { x: 0, y: 0 },
          sourceWidth: $.dimensions.width,
          sourceHeight: $.dimensions.height,
          targetWidth: V.dimensions.width,
          targetHeight: V.dimensions.height,
          width: e.dimensions.width,
          height: e.dimensions.height,
          viewport: e.viewport
        }) && C.push(I);
      }
      return C;
    }
    return e.edges;
  }), u = ve(() => [...l.value, ...a.value]), c = ve(() => {
    const C = [];
    for (const I of e.nodes)
      I.selected && C.push(I);
    return C;
  }), d = ve(() => {
    const C = [];
    for (const I of e.edges)
      I.selected && C.push(I);
    return C;
  }), v = ve(() => [
    ...c.value,
    ...d.value
  ]), y = ve(() => {
    const C = [];
    for (const I of e.nodes)
      I.dimensions.width && I.dimensions.height && I.handleBounds !== void 0 && C.push(I);
    return C;
  }), k = ve(
    () => l.value.length > 0 && y.value.length === l.value.length
  );
  return {
    getNode: o,
    getEdge: i,
    getElements: u,
    getEdgeTypes: r,
    getNodeTypes: s,
    getEdges: a,
    getNodes: l,
    getSelectedElements: v,
    getSelectedNodes: c,
    getSelectedEdges: d,
    getNodesInitialized: y,
    areNodesInitialized: k
  };
}
class Nn {
  constructor() {
    this.currentId = 0, this.flows = /* @__PURE__ */ new Map();
  }
  static getInstance() {
    var t;
    const n = (t = yn()) == null ? void 0 : t.appContext.app, o = n?.config.globalProperties.$vueFlowStorage ?? Nn.instance;
    return Nn.instance = o ?? new Nn(), n && (n.config.globalProperties.$vueFlowStorage = Nn.instance), Nn.instance;
  }
  set(t, n) {
    return this.flows.set(t, n);
  }
  get(t) {
    return this.flows.get(t);
  }
  remove(t) {
    return this.flows.delete(t);
  }
  create(t, n) {
    const o = zc(), i = Zi(o), r = {};
    for (const [v, y] of Object.entries(i.hooks)) {
      const k = `on${v.charAt(0).toUpperCase() + v.slice(1)}`;
      r[k] = y.on;
    }
    const s = {};
    for (const [v, y] of Object.entries(i.hooks))
      s[v] = y.trigger;
    const l = ve(() => {
      const v = /* @__PURE__ */ new Map();
      for (const y of i.nodes)
        v.set(y.id, y);
      return v;
    }), a = ve(() => {
      const v = /* @__PURE__ */ new Map();
      for (const y of i.edges)
        v.set(y.id, y);
      return v;
    }), u = o0(i, l, a), c = Ty(i, l, a);
    c.setState({ ...i, ...n });
    const d = {
      ...r,
      ...u,
      ...c,
      ...Kh(i),
      nodeLookup: l,
      edgeLookup: a,
      emits: s,
      id: t,
      vueFlowVersion: "1.48.2",
      $destroy: () => {
        this.remove(t);
      }
    };
    return this.set(t, d), d;
  }
  getId() {
    return `vue-flow-${this.currentId++}`;
  }
}
function Le(e) {
  const t = Nn.getInstance(), n = ds(), o = typeof e == "object", i = o ? e : { id: e }, r = i.id, s = r ?? n?.vueFlowId;
  let l;
  if (n) {
    const a = zt(ga, null);
    typeof a < "u" && a !== null && (!s || a.id === s) && (l = a);
  }
  if (l || s && (l = t.get(s)), !l || s && l.id !== s) {
    const a = r ?? t.getId(), u = t.create(a, i);
    l = u, (n ?? Da(!0)).run(() => {
      Me(
        u.applyDefault,
        (d, v, y) => {
          const k = (I) => {
            u.applyNodeChanges(I);
          }, C = (I) => {
            u.applyEdgeChanges(I);
          };
          d ? (u.onNodesChange(k), u.onEdgesChange(C)) : (u.hooks.value.nodesChange.off(k), u.hooks.value.edgesChange.off(C)), y(() => {
            u.hooks.value.nodesChange.off(k), u.hooks.value.edgesChange.off(C);
          });
        },
        { immediate: !0 }
      ), Ao(() => {
        if (l) {
          const d = t.get(l.id);
          d ? d.$destroy() : Ko(`No store instance found for id ${l.id} in storage.`);
        }
      });
    });
  } else
    o && l.setState(i);
  if (n && ($n(ga, l), n.vueFlowId = l.id), o) {
    const a = yn();
    a?.type.name !== "VueFlow" && l.emits.error(new Qe(je.USEVUEFLOW_OPTIONS));
  }
  return l;
}
function i0(e) {
  const { emits: t, dimensions: n } = Le();
  let o;
  Ft(() => {
    const i = () => {
      var r, s;
      if (!e.value || !(((s = (r = e.value).checkVisibility) == null ? void 0 : s.call(r)) ?? !0))
        return;
      const l = lr(e.value);
      (l.width === 0 || l.height === 0) && t.error(new Qe(je.MISSING_VIEWPORT_DIMENSIONS)), n.value = { width: l.width || 500, height: l.height || 500 };
    };
    i(), window.addEventListener("resize", i), e.value && (o = new ResizeObserver(() => i()), o.observe(e.value)), Qi(() => {
      window.removeEventListener("resize", i), o && e.value && o.unobserve(e.value);
    });
  });
}
const r0 = {
  name: "UserSelection",
  compatConfig: { MODE: 3 }
}, s0 = /* @__PURE__ */ He({
  ...r0,
  props: {
    userSelectionRect: {}
  },
  setup(e) {
    return (t, n) => (A(), z("div", {
      class: "vue-flow__selection vue-flow__container",
      style: ot({
        width: `${t.userSelectionRect.width}px`,
        height: `${t.userSelectionRect.height}px`,
        transform: `translate(${t.userSelectionRect.x}px, ${t.userSelectionRect.y}px)`
      })
    }, null, 4));
  }
}), l0 = ["tabIndex"], a0 = {
  name: "NodesSelection",
  compatConfig: { MODE: 3 }
}, u0 = /* @__PURE__ */ He({
  ...a0,
  setup(e) {
    const { emits: t, viewport: n, getSelectedNodes: o, noPanClassName: i, disableKeyboardA11y: r, userSelectionActive: s } = Le(), l = Bc(), a = ye(null), u = Oc({
      el: a,
      onStart(k) {
        t.selectionDragStart(k), t.nodeDragStart(k);
      },
      onDrag(k) {
        t.selectionDrag(k), t.nodeDrag(k);
      },
      onStop(k) {
        t.selectionDragStop(k), t.nodeDragStop(k);
      }
    });
    Ft(() => {
      var k;
      r.value || (k = a.value) == null || k.focus({ preventScroll: !0 });
    });
    const c = ve(() => Ec(o.value)), d = ve(() => ({
      width: `${c.value.width}px`,
      height: `${c.value.height}px`,
      top: `${c.value.y}px`,
      left: `${c.value.x}px`
    }));
    function v(k) {
      t.selectionContextMenu({ event: k, nodes: o.value });
    }
    function y(k) {
      r.value || Zn[k.key] && (k.preventDefault(), l(
        {
          x: Zn[k.key].x,
          y: Zn[k.key].y
        },
        k.shiftKey
      ));
    }
    return (k, C) => !se(s) && c.value.width && c.value.height ? (A(), z("div", {
      key: 0,
      class: Je(["vue-flow__nodesselection vue-flow__container", se(i)]),
      style: ot({ transform: `translate(${se(n).x}px,${se(n).y}px) scale(${se(n).zoom})` })
    }, [
      E("div", {
        ref_key: "el",
        ref: a,
        class: Je([{ dragging: se(u) }, "vue-flow__nodesselection-rect"]),
        style: ot(d.value),
        tabIndex: se(r) ? void 0 : -1,
        onContextmenu: v,
        onKeydown: y
      }, null, 46, l0)
    ], 6)) : fe("", !0);
  }
});
function c0(e, t) {
  return {
    x: e.clientX - t.left,
    y: e.clientY - t.top
  };
}
const d0 = {
  name: "Pane",
  compatConfig: { MODE: 3 }
}, f0 = /* @__PURE__ */ He({
  ...d0,
  props: {
    isSelecting: { type: Boolean },
    selectionKeyPressed: { type: Boolean }
  },
  setup(e) {
    const {
      vueFlowRef: t,
      nodes: n,
      viewport: o,
      emits: i,
      userSelectionActive: r,
      removeSelectedElements: s,
      userSelectionRect: l,
      elementsSelectable: a,
      nodesSelectionActive: u,
      getSelectedEdges: c,
      getSelectedNodes: d,
      removeNodes: v,
      removeEdges: y,
      selectionMode: k,
      deleteKeyCode: C,
      multiSelectionKeyCode: I,
      multiSelectionActive: $,
      edgeLookup: V,
      nodeLookup: S,
      connectionLookup: N,
      defaultEdgeOptions: Y,
      connectionStartHandle: Z,
      panOnDrag: q
    } = Le(), X = pn(null), oe = pn(/* @__PURE__ */ new Set()), J = pn(/* @__PURE__ */ new Set()), W = pn(null), P = Re(() => a.value && (e.isSelecting || r.value)), ce = Re(() => Z.value !== null);
    let T = !1, G = !1;
    const D = No(C, { actInsideInputWithModifier: !1 }), L = No(I);
    Me(D, (ae) => {
      ae && (v(d.value), y(c.value), u.value = !1);
    }), Me(L, (ae) => {
      $.value = ae;
    });
    function F(ae, re) {
      return (de) => {
        de.target === re && ae?.(de);
      };
    }
    function Q(ae) {
      if (T || ce.value) {
        T = !1;
        return;
      }
      i.paneClick(ae), s(), u.value = !1;
    }
    function ee(ae) {
      var re;
      if (Array.isArray(q.value) && ((re = q.value) != null && re.includes(2))) {
        ae.preventDefault();
        return;
      }
      i.paneContextMenu(ae);
    }
    function ie(ae) {
      i.paneScroll(ae);
    }
    function le(ae) {
      var re, de, ke;
      if (W.value = ((re = t.value) == null ? void 0 : re.getBoundingClientRect()) ?? null, !a.value || !e.isSelecting || ae.button !== 0 || ae.target !== X.value || !W.value)
        return;
      (ke = (de = ae.target) == null ? void 0 : de.setPointerCapture) == null || ke.call(de, ae.pointerId);
      const { x: $e, y: me } = c0(ae, W.value);
      G = !0, T = !1, s(), l.value = {
        width: 0,
        height: 0,
        startX: $e,
        startY: me,
        x: $e,
        y: me
      }, i.selectionStart(ae);
    }
    function we(ae) {
      var re;
      if (!W.value || !l.value)
        return;
      T = !0;
      const { x: de, y: ke } = Vt(ae, W.value), { startX: $e = 0, startY: me = 0 } = l.value, ge = {
        startX: $e,
        startY: me,
        x: de < $e ? de : $e,
        y: ke < me ? ke : me,
        width: Math.abs(de - $e),
        height: Math.abs(ke - me)
      }, g = oe.value, x = J.value;
      oe.value = new Set(
        Cc(n.value, ge, o.value, k.value === As.Partial, !0).map(
          (p) => p.id
        )
      ), J.value = /* @__PURE__ */ new Set();
      const h = ((re = Y.value) == null ? void 0 : re.selectable) ?? !0;
      for (const p of oe.value) {
        const f = N.value.get(p);
        if (f)
          for (const { edgeId: _ } of f.values()) {
            const b = V.value.get(_);
            b && (b.selectable ?? h) && J.value.add(_);
          }
      }
      if (!pa(g, oe.value)) {
        const p = fn(S.value, oe.value, !0);
        i.nodesChange(p);
      }
      if (!pa(x, J.value)) {
        const p = fn(V.value, J.value);
        i.edgesChange(p);
      }
      l.value = ge, r.value = !0, u.value = !1;
    }
    function Se(ae) {
      var re;
      ae.button !== 0 || !G || ((re = ae.target) == null || re.releasePointerCapture(ae.pointerId), !r.value && l.value && ae.target === X.value && Q(ae), r.value = !1, l.value = null, u.value = oe.value.size > 0, i.selectionEnd(ae), e.selectionKeyPressed && (T = !1), G = !1);
    }
    return (ae, re) => (A(), z("div", {
      ref_key: "container",
      ref: X,
      class: Je(["vue-flow__pane vue-flow__container", { selection: ae.isSelecting }]),
      onClick: re[0] || (re[0] = (de) => P.value ? void 0 : F(Q, X.value)(de)),
      onContextmenu: re[1] || (re[1] = (de) => F(ee, X.value)(de)),
      onWheelPassive: re[2] || (re[2] = (de) => F(ie, X.value)(de)),
      onPointerenter: re[3] || (re[3] = (de) => P.value ? void 0 : se(i).paneMouseEnter(de)),
      onPointerdown: re[4] || (re[4] = (de) => P.value ? le(de) : se(i).paneMouseMove(de)),
      onPointermove: re[5] || (re[5] = (de) => P.value ? we(de) : se(i).paneMouseMove(de)),
      onPointerup: re[6] || (re[6] = (de) => P.value ? Se(de) : void 0),
      onPointerleave: re[7] || (re[7] = (de) => se(i).paneMouseLeave(de))
    }, [
      Ue(ae.$slots, "default"),
      se(r) && se(l) ? (A(), We(s0, {
        key: 0,
        "user-selection-rect": se(l)
      }, null, 8, ["user-selection-rect"])) : fe("", !0),
      se(u) && se(d).length ? (A(), We(u0, { key: 1 })) : fe("", !0)
    ], 34));
  }
}), h0 = {
  name: "Transform",
  compatConfig: { MODE: 3 }
}, p0 = /* @__PURE__ */ He({
  ...h0,
  setup(e) {
    const { viewport: t, fitViewOnInit: n, fitViewOnInitDone: o } = Le(), i = ve(() => n.value ? !o.value : !1), r = ve(() => `translate(${t.value.x}px,${t.value.y}px) scale(${t.value.zoom})`);
    return (s, l) => (A(), z("div", {
      class: "vue-flow__transformationpane vue-flow__container",
      style: ot({ transform: r.value, opacity: i.value ? 0 : void 0 })
    }, [
      Ue(s.$slots, "default")
    ], 4));
  }
}), g0 = {
  name: "Viewport",
  compatConfig: { MODE: 3 }
}, v0 = /* @__PURE__ */ He({
  ...g0,
  setup(e) {
    const {
      minZoom: t,
      maxZoom: n,
      defaultViewport: o,
      translateExtent: i,
      zoomActivationKeyCode: r,
      selectionKeyCode: s,
      panActivationKeyCode: l,
      panOnScroll: a,
      panOnScrollMode: u,
      panOnScrollSpeed: c,
      panOnDrag: d,
      zoomOnDoubleClick: v,
      zoomOnPinch: y,
      zoomOnScroll: k,
      preventScrolling: C,
      noWheelClassName: I,
      noPanClassName: $,
      emits: V,
      connectionStartHandle: S,
      userSelectionActive: N,
      paneDragging: Y,
      d3Zoom: Z,
      d3Selection: q,
      d3ZoomHandler: X,
      viewport: oe,
      viewportRef: J,
      paneClickDistance: W
    } = Le();
    i0(J);
    const P = pn(!1), ce = pn(!1);
    let T = null, G = !1, D = 0, L = {
      x: 0,
      y: 0,
      zoom: 0
    };
    const F = No(l), Q = No(s), ee = No(r), ie = Re(
      () => (!Q.value || Q.value && s.value === !0) && (F.value || d.value)
    ), le = Re(() => F.value || a.value), we = Re(() => s.value === !0 && ie.value !== !0), Se = Re(
      () => Q.value && s.value !== !0 || N.value || we.value
    ), ae = Re(() => S.value !== null);
    Ft(() => {
      if (!J.value) {
        Ko("Viewport element is missing");
        return;
      }
      const me = J.value, ge = me.getBoundingClientRect(), g = Pm().clickDistance(W.value).scaleExtent([t.value, n.value]).translateExtent(i.value), x = Et(me).call(g), h = x.on("wheel.zoom"), p = no.translate(o.value.x ?? 0, o.value.y ?? 0).scale(Dn(o.value.zoom ?? 1, t.value, n.value)), f = [
        [0, 0],
        [ge.width, ge.height]
      ], _ = g.constrain()(p, f, i.value);
      g.transform(x, _), g.wheelDelta(ea), Z.value = g, q.value = x, X.value = h, oe.value = { x: _.x, y: _.y, zoom: _.k }, g.on("start", (b) => {
        var B;
        if (!b.sourceEvent)
          return null;
        D = b.sourceEvent.button, P.value = !0;
        const O = ke(b.transform);
        ((B = b.sourceEvent) == null ? void 0 : B.type) === "mousedown" && (Y.value = !0), L = O, V.viewportChangeStart(O), V.moveStart({ event: b, flowTransform: O });
      }), g.on("end", (b) => {
        if (!b.sourceEvent)
          return null;
        if (P.value = !1, Y.value = !1, re(ie.value, D ?? 0) && !G && V.paneContextMenu(b.sourceEvent), G = !1, de(L, b.transform)) {
          const B = ke(b.transform);
          L = B, V.viewportChangeEnd(B), V.moveEnd({ event: b, flowTransform: B });
        }
      }), g.filter((b) => {
        var B;
        const O = ee.value || k.value, R = y.value && b.ctrlKey, U = b.button, H = b.type === "wheel";
        if (U === 1 && b.type === "mousedown" && ($e(b, "vue-flow__node") || $e(b, "vue-flow__edge")))
          return !0;
        if (!ie.value && !O && !le.value && !v.value && !y.value || N.value || ae.value && !H || !v.value && b.type === "dblclick" || $e(b, I.value) && H || $e(b, $.value) && (!H || le.value && H && !ee.value) || !y.value && b.ctrlKey && H || !O && !le.value && !R && H)
          return !1;
        if (!y && b.type === "touchstart" && ((B = b.touches) == null ? void 0 : B.length) > 1)
          return b.preventDefault(), !1;
        if (!ie.value && (b.type === "mousedown" || b.type === "touchstart") || we.value && Array.isArray(d.value) && d.value.includes(0) && U === 0 || Array.isArray(d.value) && !d.value.includes(U) && (b.type === "mousedown" || b.type === "touchstart"))
          return !1;
        const j = Array.isArray(d.value) && d.value.includes(U) || s.value === !0 && Array.isArray(d.value) && !d.value.includes(0) || !U || U <= 1;
        return (!b.ctrlKey || F.value || H) && j;
      }), Me(
        [N, ie],
        () => {
          N.value && !P.value ? g.on("zoom", null) : N.value || g.on("zoom", (b) => {
            oe.value = { x: b.transform.x, y: b.transform.y, zoom: b.transform.k };
            const B = ke(b.transform);
            G = re(ie.value, D ?? 0), V.viewportChange(B), V.move({ event: b, flowTransform: B });
          });
        },
        { immediate: !0 }
      ), Me(
        [N, le, u, ee, y, C, I],
        () => {
          le.value && !ee.value && !N.value ? x.on(
            "wheel.zoom",
            (b) => {
              if ($e(b, I.value))
                return !1;
              const B = ee.value || k.value, O = y.value && b.ctrlKey;
              if (!(!C.value || le.value || B || O))
                return !1;
              b.preventDefault(), b.stopImmediatePropagation();
              const U = x.property("__zoom").k || 1, H = Fi();
              if (!F.value && b.ctrlKey && y.value && H) {
                const Ne = Dt(b), et = ea(b), Ze = U * 2 ** et;
                g.scaleTo(x, Ze, Ne, b);
                return;
              }
              const j = b.deltaMode === 1 ? 20 : 1;
              let ne = u.value === Co.Vertical ? 0 : b.deltaX * j, xe = u.value === Co.Horizontal ? 0 : b.deltaY * j;
              !H && b.shiftKey && u.value !== Co.Vertical && !ne && xe && (ne = xe, xe = 0), g.translateBy(
                x,
                -(ne / U) * c.value,
                -(xe / U) * c.value
              );
              const Ce = ke(x.property("__zoom"));
              T && clearTimeout(T), ce.value ? (V.move({ event: b, flowTransform: Ce }), V.viewportChange(Ce), T = setTimeout(() => {
                V.moveEnd({ event: b, flowTransform: Ce }), V.viewportChangeEnd(Ce), ce.value = !1;
              }, 150)) : (ce.value = !0, V.moveStart({ event: b, flowTransform: Ce }), V.viewportChangeStart(Ce));
            },
            { passive: !1 }
          ) : typeof h < "u" && x.on(
            "wheel.zoom",
            function(b, B) {
              const O = !C.value && b.type === "wheel" && !b.ctrlKey, R = ee.value || k.value, U = y.value && b.ctrlKey;
              if (!R && !a.value && !U && b.type === "wheel" || O || $e(b, I.value))
                return null;
              b.preventDefault(), h.call(this, b, B);
            },
            { passive: !1 }
          );
        },
        { immediate: !0 }
      );
    });
    function re(me, ge) {
      return ge === 2 && Array.isArray(me) && me.includes(2);
    }
    function de(me, ge) {
      return me.x !== ge.x && !Number.isNaN(ge.x) || me.y !== ge.y && !Number.isNaN(ge.y) || me.zoom !== ge.k && !Number.isNaN(ge.k);
    }
    function ke(me) {
      return {
        x: me.x,
        y: me.y,
        zoom: me.k
      };
    }
    function $e(me, ge) {
      return me.target.closest(`.${ge}`);
    }
    return (me, ge) => (A(), z("div", {
      ref_key: "viewportRef",
      ref: J,
      class: "vue-flow__viewport vue-flow__container"
    }, [
      Ie(f0, {
        "is-selecting": Se.value,
        "selection-key-pressed": se(Q),
        class: Je({
          connecting: ae.value,
          dragging: se(Y),
          draggable: se(d) === !0 || Array.isArray(se(d)) && se(d).includes(0)
        })
      }, {
        default: _t(() => [
          Ie(p0, null, {
            default: _t(() => [
              Ue(me.$slots, "default")
            ]),
            _: 3
          })
        ]),
        _: 3
      }, 8, ["is-selecting", "selection-key-pressed", "class"])
    ], 512));
  }
}), m0 = ["id"], y0 = ["id"], _0 = ["id"], w0 = {
  name: "A11yDescriptions",
  compatConfig: { MODE: 3 }
}, b0 = /* @__PURE__ */ He({
  ...w0,
  setup(e) {
    const { id: t, disableKeyboardA11y: n, ariaLiveMessage: o } = Le();
    return (i, r) => (A(), z(pe, null, [
      E("div", {
        id: `${se(vc)}-${se(t)}`,
        style: { display: "none" }
      }, " Press enter or space to select a node. " + te(se(n) ? "" : "You can then use the arrow keys to move the node around.") + " You can then use the arrow keys to move the node around, press delete to remove it and press escape to cancel. ", 9, m0),
      E("div", {
        id: `${se(mc)}-${se(t)}`,
        style: { display: "none" }
      }, " Press enter or space to select an edge. You can then press delete to remove it or press escape to cancel. ", 8, y0),
      se(n) ? fe("", !0) : (A(), z("div", {
        key: 0,
        id: `${se(Bm)}-${se(t)}`,
        "aria-live": "assertive",
        "aria-atomic": "true",
        style: { position: "absolute", width: "1px", height: "1px", margin: "-1px", border: "0", padding: "0", overflow: "hidden", clip: "rect(0px, 0px, 0px, 0px)", "clip-path": "inset(100%)" }
      }, te(se(o)), 9, _0))
    ], 64));
  }
});
function x0() {
  const e = Le();
  Me(
    () => e.viewportHelper.value.viewportInitialized,
    (t) => {
      t && setTimeout(() => {
        e.emits.init(e), e.emits.paneReady(e);
      }, 1);
    }
  );
}
function S0(e, t, n) {
  return n === he.Left ? e - t : n === he.Right ? e + t : e;
}
function E0(e, t, n) {
  return n === he.Top ? e - t : n === he.Bottom ? e + t : e;
}
const Vs = function({
  radius: e = 10,
  centerX: t = 0,
  centerY: n = 0,
  position: o = he.Top,
  type: i
}) {
  return Oe("circle", {
    class: `vue-flow__edgeupdater vue-flow__edgeupdater-${i}`,
    cx: S0(t, e, o),
    cy: E0(n, e, o),
    r: e,
    stroke: "transparent",
    fill: "transparent"
  });
};
Vs.props = ["radius", "centerX", "centerY", "position", "type"];
Vs.compatConfig = { MODE: 3 };
const wa = Vs, C0 = /* @__PURE__ */ He({
  name: "Edge",
  compatConfig: { MODE: 3 },
  props: ["id"],
  setup(e) {
    const {
      id: t,
      addSelectedEdges: n,
      connectionMode: o,
      edgeUpdaterRadius: i,
      emits: r,
      nodesSelectionActive: s,
      noPanClassName: l,
      getEdgeTypes: a,
      removeSelectedEdges: u,
      findEdge: c,
      findNode: d,
      isValidConnection: v,
      multiSelectionActive: y,
      disableKeyboardA11y: k,
      elementsSelectable: C,
      edgesUpdatable: I,
      edgesFocusable: $,
      hooks: V
    } = Le(), S = ve(() => c(e.id)), { emit: N, on: Y } = gy(S.value, r), Z = zt(ur), q = yn(), X = ye(!1), oe = ye(!1), J = ye(""), W = ye(null), P = ye("source"), ce = ye(null), T = Re(
      () => typeof S.value.selectable > "u" ? C.value : S.value.selectable
    ), G = Re(() => typeof S.value.updatable > "u" ? I.value : S.value.updatable), D = Re(() => typeof S.value.focusable > "u" ? $.value : S.value.focusable);
    $n(fy, e.id), $n(hy, ce);
    const L = ve(() => S.value.class instanceof Function ? S.value.class(S.value) : S.value.class), F = ve(() => S.value.style instanceof Function ? S.value.style(S.value) : S.value.style), Q = ve(() => {
      const p = S.value.type || "default", f = Z?.[`edge-${p}`];
      if (f)
        return f;
      let _ = S.value.template ?? a.value[p];
      if (typeof _ == "string" && q) {
        const b = Object.keys(q.appContext.components);
        b && b.includes(p) && (_ = du(p, !1));
      }
      return _ && typeof _ != "string" ? _ : (r.error(new Qe(je.EDGE_TYPE_MISSING, _)), !1);
    }), { handlePointerDown: ee } = Rc({
      nodeId: J,
      handleId: W,
      type: P,
      isValidConnection: v,
      edgeUpdaterType: P,
      onEdgeUpdate: we,
      onEdgeUpdateEnd: Se
    });
    return () => {
      const p = d(S.value.source), f = d(S.value.target), _ = "pathOptions" in S.value ? S.value.pathOptions : {};
      if (!p && !f)
        return r.error(new Qe(je.EDGE_SOURCE_TARGET_MISSING, S.value.id, S.value.source, S.value.target)), null;
      if (!p)
        return r.error(new Qe(je.EDGE_SOURCE_MISSING, S.value.id, S.value.source)), null;
      if (!f)
        return r.error(new Qe(je.EDGE_TARGET_MISSING, S.value.id, S.value.target)), null;
      if (!S.value || S.value.hidden || p.hidden || f.hidden)
        return null;
      let b;
      o.value === vn.Strict ? b = p.handleBounds.source : b = [...p.handleBounds.source || [], ...p.handleBounds.target || []];
      const B = aa(b, S.value.sourceHandle);
      let O;
      o.value === vn.Strict ? O = f.handleBounds.target : O = [...f.handleBounds.target || [], ...f.handleBounds.source || []];
      const R = aa(O, S.value.targetHandle), U = B?.position || he.Bottom, H = R?.position || he.Top, { x: j, y: ne } = oo(p, B, U), { x: xe, y: Ce } = oo(f, R, H);
      return S.value.sourceX = j, S.value.sourceY = ne, S.value.targetX = xe, S.value.targetY = Ce, Oe(
        "g",
        {
          ref: ce,
          key: e.id,
          "data-id": e.id,
          class: [
            "vue-flow__edge",
            `vue-flow__edge-${Q.value === !1 ? "default" : S.value.type || "default"}`,
            l.value,
            L.value,
            {
              updating: X.value,
              selected: S.value.selected,
              animated: S.value.animated,
              inactive: !T.value && !V.value.edgeClick.hasListeners()
            }
          ],
          tabIndex: D.value ? 0 : void 0,
          "aria-label": S.value.ariaLabel === null ? void 0 : S.value.ariaLabel ?? `Edge from ${S.value.source} to ${S.value.target}`,
          "aria-describedby": D.value ? `${mc}-${t}` : void 0,
          "aria-roledescription": "edge",
          role: D.value ? "group" : "img",
          ...S.value.domAttributes,
          onClick: re,
          onContextmenu: de,
          onDblclick: ke,
          onMouseenter: $e,
          onMousemove: me,
          onMouseleave: ge,
          onKeyDown: D.value ? h : void 0
        },
        [
          oe.value ? null : Oe(Q.value === !1 ? a.value.default : Q.value, {
            id: e.id,
            sourceNode: p,
            targetNode: f,
            source: S.value.source,
            target: S.value.target,
            type: S.value.type,
            updatable: G.value,
            selected: S.value.selected,
            animated: S.value.animated,
            label: S.value.label,
            labelStyle: S.value.labelStyle,
            labelShowBg: S.value.labelShowBg,
            labelBgStyle: S.value.labelBgStyle,
            labelBgPadding: S.value.labelBgPadding,
            labelBgBorderRadius: S.value.labelBgBorderRadius,
            data: S.value.data,
            events: { ...S.value.events, ...Y },
            style: F.value,
            markerStart: `url('#${Ho(S.value.markerStart, t)}')`,
            markerEnd: `url('#${Ho(S.value.markerEnd, t)}')`,
            sourcePosition: U,
            targetPosition: H,
            sourceX: j,
            sourceY: ne,
            targetX: xe,
            targetY: Ce,
            sourceHandleId: S.value.sourceHandle,
            targetHandleId: S.value.targetHandle,
            interactionWidth: S.value.interactionWidth,
            ..._
          }),
          [
            G.value === "source" || G.value === !0 ? [
              Oe(
                "g",
                {
                  onMousedown: g,
                  onMouseenter: ie,
                  onMouseout: le
                },
                Oe(wa, {
                  position: U,
                  centerX: j,
                  centerY: ne,
                  radius: i.value,
                  type: "source",
                  "data-type": "source"
                })
              )
            ] : null,
            G.value === "target" || G.value === !0 ? [
              Oe(
                "g",
                {
                  onMousedown: x,
                  onMouseenter: ie,
                  onMouseout: le
                },
                Oe(wa, {
                  position: H,
                  centerX: xe,
                  centerY: Ce,
                  radius: i.value,
                  type: "target",
                  "data-type": "target"
                })
              )
            ] : null
          ]
        ]
      );
    };
    function ie() {
      X.value = !0;
    }
    function le() {
      X.value = !1;
    }
    function we(p, f) {
      N.update({ event: p, edge: S.value, connection: f });
    }
    function Se(p) {
      N.updateEnd({ event: p, edge: S.value }), oe.value = !1;
    }
    function ae(p, f) {
      p.button === 0 && (oe.value = !0, J.value = f ? S.value.target : S.value.source, W.value = (f ? S.value.targetHandle : S.value.sourceHandle) ?? null, P.value = f ? "target" : "source", N.updateStart({ event: p, edge: S.value }), ee(p));
    }
    function re(p) {
      var f;
      const _ = { event: p, edge: S.value };
      T.value && (s.value = !1, S.value.selected && y.value ? (u([S.value]), (f = ce.value) == null || f.blur()) : n([S.value])), N.click(_);
    }
    function de(p) {
      N.contextMenu({ event: p, edge: S.value });
    }
    function ke(p) {
      N.doubleClick({ event: p, edge: S.value });
    }
    function $e(p) {
      N.mouseEnter({ event: p, edge: S.value });
    }
    function me(p) {
      N.mouseMove({ event: p, edge: S.value });
    }
    function ge(p) {
      N.mouseLeave({ event: p, edge: S.value });
    }
    function g(p) {
      ae(p, !0);
    }
    function x(p) {
      ae(p, !1);
    }
    function h(p) {
      var f;
      !k.value && yc.includes(p.key) && T.value && (p.key === "Escape" ? ((f = ce.value) == null || f.blur(), u([c(e.id)])) : n([c(e.id)]));
    }
  }
}), N0 = C0, k0 = /* @__PURE__ */ He({
  name: "ConnectionLine",
  compatConfig: { MODE: 3 },
  setup() {
    var e;
    const {
      id: t,
      connectionMode: n,
      connectionStartHandle: o,
      connectionEndHandle: i,
      connectionPosition: r,
      connectionLineType: s,
      connectionLineStyle: l,
      connectionLineOptions: a,
      connectionStatus: u,
      viewport: c,
      findNode: d
    } = Le(), v = (e = zt(ur)) == null ? void 0 : e["connection-line"], y = ve(() => {
      var V;
      return d((V = o.value) == null ? void 0 : V.nodeId);
    }), k = ve(() => {
      var V;
      return d((V = i.value) == null ? void 0 : V.nodeId) ?? null;
    }), C = ve(() => ({
      x: (r.value.x - c.value.x) / c.value.zoom,
      y: (r.value.y - c.value.y) / c.value.zoom
    })), I = ve(
      () => a.value.markerStart ? `url(#${Ho(a.value.markerStart, t)})` : ""
    ), $ = ve(
      () => a.value.markerEnd ? `url(#${Ho(a.value.markerEnd, t)})` : ""
    );
    return () => {
      var V, S, N;
      if (!y.value || !o.value)
        return null;
      const Y = o.value.id, Z = o.value.type, q = y.value.handleBounds;
      let X = q?.[Z] ?? [];
      if (n.value === vn.Loose) {
        const F = q?.[Z === "source" ? "target" : "source"] ?? [];
        X = [...X, ...F];
      }
      if (!X)
        return null;
      const oe = (Y ? X.find((F) => F.id === Y) : X[0]) ?? null, J = oe?.position ?? he.Top, { x: W, y: P } = oo(y.value, oe, J);
      let ce = null;
      k.value && (n.value === vn.Strict ? ce = ((V = k.value.handleBounds[Z === "source" ? "target" : "source"]) == null ? void 0 : V.find(
        (F) => {
          var Q;
          return F.id === ((Q = i.value) == null ? void 0 : Q.id);
        }
      )) || null : ce = ((S = [...k.value.handleBounds.source ?? [], ...k.value.handleBounds.target ?? []]) == null ? void 0 : S.find(
        (F) => {
          var Q;
          return F.id === ((Q = i.value) == null ? void 0 : Q.id);
        }
      )) || null);
      const T = ((N = i.value) == null ? void 0 : N.position) ?? (J ? is[J] : null);
      if (!J || !T)
        return null;
      const G = s.value ?? a.value.type ?? Cn.Bezier;
      let D = "";
      const L = {
        sourceX: W,
        sourceY: P,
        sourcePosition: J,
        targetX: C.value.x,
        targetY: C.value.y,
        targetPosition: T
      };
      return G === Cn.Bezier ? [D] = Rs(L) : G === Cn.Step ? [D] = Lo({
        ...L,
        borderRadius: 0
      }) : G === Cn.SmoothStep ? [D] = Lo(L) : G === Cn.SimpleBezier ? [D] = Fc(L) : D = `M${W},${P} ${C.value.x},${C.value.y}`, Oe(
        "svg",
        { class: "vue-flow__edges vue-flow__connectionline vue-flow__container" },
        Oe(
          "g",
          { class: "vue-flow__connection" },
          v ? Oe(v, {
            sourceX: W,
            sourceY: P,
            sourcePosition: J,
            targetX: C.value.x,
            targetY: C.value.y,
            targetPosition: T,
            sourceNode: y.value,
            sourceHandle: oe,
            targetNode: k.value,
            targetHandle: ce,
            markerEnd: $.value,
            markerStart: I.value,
            connectionStatus: u.value
          }) : Oe("path", {
            d: D,
            class: [a.value.class, u.value, "vue-flow__connection-path"],
            style: {
              ...l.value,
              ...a.value.style
            },
            "marker-end": $.value,
            "marker-start": I.value
          })
        )
      );
    };
  }
}), T0 = k0, M0 = ["id", "markerWidth", "markerHeight", "markerUnits", "orient"], I0 = {
  name: "MarkerType",
  compatConfig: { MODE: 3 }
}, $0 = /* @__PURE__ */ He({
  ...I0,
  props: {
    id: {},
    type: {},
    color: { default: "none" },
    width: { default: 12.5 },
    height: { default: 12.5 },
    markerUnits: { default: "strokeWidth" },
    orient: { default: "auto-start-reverse" },
    strokeWidth: { default: 1 }
  },
  setup(e) {
    return (t, n) => (A(), z("marker", {
      id: t.id,
      class: "vue-flow__arrowhead",
      viewBox: "-10 -10 20 20",
      refX: "0",
      refY: "0",
      markerWidth: `${t.width}`,
      markerHeight: `${t.height}`,
      markerUnits: t.markerUnits,
      orient: t.orient
    }, [
      t.type === se(ns).ArrowClosed ? (A(), z("polyline", {
        key: 0,
        style: ot({
          stroke: t.color,
          fill: t.color,
          strokeWidth: t.strokeWidth
        }),
        "stroke-linecap": "round",
        "stroke-linejoin": "round",
        points: "-5,-4 0,0 -5,4 -5,-4"
      }, null, 4)) : fe("", !0),
      t.type === se(ns).Arrow ? (A(), z("polyline", {
        key: 1,
        style: ot({
          stroke: t.color,
          strokeWidth: t.strokeWidth
        }),
        "stroke-linecap": "round",
        "stroke-linejoin": "round",
        fill: "none",
        points: "-5,-4 0,0 -5,4"
      }, null, 4)) : fe("", !0)
    ], 8, M0));
  }
}), P0 = {
  class: "vue-flow__marker vue-flow__container",
  "aria-hidden": "true"
}, A0 = {
  name: "MarkerDefinitions",
  compatConfig: { MODE: 3 }
}, D0 = /* @__PURE__ */ He({
  ...A0,
  setup(e) {
    const { id: t, edges: n, connectionLineOptions: o, defaultMarkerColor: i } = Le(), r = ve(() => {
      const s = /* @__PURE__ */ new Set(), l = [], a = (u) => {
        if (u) {
          const c = Ho(u, t);
          s.has(c) || (typeof u == "object" ? l.push({ ...u, id: c, color: u.color || i.value }) : l.push({ id: c, color: i.value, type: u }), s.add(c));
        }
      };
      for (const u of [o.value.markerEnd, o.value.markerStart])
        a(u);
      for (const u of n.value)
        for (const c of [u.markerStart, u.markerEnd])
          a(c);
      return l.sort((u, c) => u.id.localeCompare(c.id));
    });
    return (s, l) => (A(), z("svg", P0, [
      E("defs", null, [
        (A(!0), z(pe, null, Ve(r.value, (a) => (A(), We($0, {
          id: a.id,
          key: a.id,
          type: a.type,
          color: a.color,
          width: a.width,
          height: a.height,
          markerUnits: a.markerUnits,
          "stroke-width": a.strokeWidth,
          orient: a.orient
        }, null, 8, ["id", "type", "color", "width", "height", "markerUnits", "stroke-width", "orient"]))), 128))
      ])
    ]));
  }
}), O0 = {
  name: "Edges",
  compatConfig: { MODE: 3 }
}, R0 = /* @__PURE__ */ He({
  ...O0,
  setup(e) {
    const { findNode: t, getEdges: n, elevateEdgesOnSelect: o } = Le();
    return (i, r) => (A(), z(pe, null, [
      Ie(D0),
      (A(!0), z(pe, null, Ve(se(n), (s) => (A(), z("svg", {
        key: s.id,
        class: "vue-flow__edges vue-flow__container",
        style: ot({ zIndex: se(ey)(s, se(t), se(o)) })
      }, [
        Ie(se(N0), {
          id: s.id
        }, null, 8, ["id"])
      ], 4))), 128)),
      Ie(se(T0))
    ], 64));
  }
}), V0 = /* @__PURE__ */ He({
  name: "Node",
  compatConfig: { MODE: 3 },
  props: ["id", "resizeObserver"],
  setup(e) {
    const {
      id: t,
      noPanClassName: n,
      selectNodesOnDrag: o,
      nodesSelectionActive: i,
      multiSelectionActive: r,
      emits: s,
      removeSelectedNodes: l,
      addSelectedNodes: a,
      updateNodeDimensions: u,
      onUpdateNodeInternals: c,
      getNodeTypes: d,
      nodeExtent: v,
      elevateNodesOnSelect: y,
      disableKeyboardA11y: k,
      ariaLiveMessage: C,
      snapToGrid: I,
      snapGrid: $,
      nodeDragThreshold: V,
      nodesDraggable: S,
      elementsSelectable: N,
      nodesConnectable: Y,
      nodesFocusable: Z,
      hooks: q
    } = Le(), X = ye(null);
    $n(Dc, X), $n(Ac, e.id);
    const oe = zt(ur), J = yn(), W = Bc(), { node: P, parentNode: ce } = Vc(e.id), { emit: T, on: G } = _y(P, s), D = Re(() => typeof P.draggable > "u" ? S.value : P.draggable), L = Re(() => typeof P.selectable > "u" ? N.value : P.selectable), F = Re(() => typeof P.connectable > "u" ? Y.value : P.connectable), Q = Re(() => typeof P.focusable > "u" ? Z.value : P.focusable), ee = ve(
      () => L.value || D.value || q.value.nodeClick.hasListeners() || q.value.nodeDoubleClick.hasListeners() || q.value.nodeMouseEnter.hasListeners() || q.value.nodeMouseMove.hasListeners() || q.value.nodeMouseLeave.hasListeners()
    ), ie = Re(() => !!P.dimensions.width && !!P.dimensions.height), le = ve(() => {
      const f = P.type || "default", _ = oe?.[`node-${f}`];
      if (_)
        return _;
      let b = P.template || d.value[f];
      if (typeof b == "string" && J) {
        const B = Object.keys(J.appContext.components);
        B && B.includes(f) && (b = du(f, !1));
      }
      return b && typeof b != "string" ? b : (s.error(new Qe(je.NODE_TYPE_MISSING, b)), !1);
    }), we = Oc({
      id: e.id,
      el: X,
      disabled: () => !D.value,
      selectable: L,
      dragHandle: () => P.dragHandle,
      onStart(f) {
        T.dragStart(f);
      },
      onDrag(f) {
        T.drag(f);
      },
      onStop(f) {
        T.dragStop(f);
      },
      onClick(f) {
        h(f);
      }
    }), Se = ve(() => P.class instanceof Function ? P.class(P) : P.class), ae = ve(() => {
      const f = (P.style instanceof Function ? P.style(P) : P.style) || {}, _ = P.width instanceof Function ? P.width(P) : P.width, b = P.height instanceof Function ? P.height(P) : P.height;
      return !f.width && _ && (f.width = typeof _ == "string" ? _ : `${_}px`), !f.height && b && (f.height = typeof b == "string" ? b : `${b}px`), f;
    }), re = Re(() => Number(P.zIndex ?? ae.value.zIndex ?? 0));
    return c((f) => {
      (f.includes(e.id) || !f.length) && ke();
    }), Ft(() => {
      Me(
        () => P.hidden,
        (f = !1, _, b) => {
          !f && X.value && (e.resizeObserver.observe(X.value), b(() => {
            X.value && e.resizeObserver.unobserve(X.value);
          }));
        },
        { immediate: !0, flush: "post" }
      );
    }), Me([() => P.type, () => P.sourcePosition, () => P.targetPosition], () => {
      xt(() => {
        u([{ id: e.id, nodeElement: X.value, forceUpdate: !0 }]);
      });
    }), Me(
      [
        () => P.position.x,
        () => P.position.y,
        () => {
          var f;
          return (f = ce.value) == null ? void 0 : f.computedPosition.x;
        },
        () => {
          var f;
          return (f = ce.value) == null ? void 0 : f.computedPosition.y;
        },
        () => {
          var f;
          return (f = ce.value) == null ? void 0 : f.computedPosition.z;
        },
        re,
        () => P.selected,
        () => P.dimensions.height,
        () => P.dimensions.width,
        () => {
          var f;
          return (f = ce.value) == null ? void 0 : f.dimensions.height;
        },
        () => {
          var f;
          return (f = ce.value) == null ? void 0 : f.dimensions.width;
        }
      ],
      ([f, _, b, B, O, R]) => {
        const U = {
          x: f,
          y: _,
          z: R + (y.value && P.selected ? 1e3 : 0)
        };
        typeof b < "u" && typeof B < "u" ? P.computedPosition = Km({ x: b, y: B, z: O }, U) : P.computedPosition = U;
      },
      { flush: "post", immediate: !0 }
    ), Me([() => P.extent, v], ([f, _], [b, B]) => {
      (f !== b || _ !== B) && de();
    }), P.extent === "parent" || typeof P.extent == "object" && "range" in P.extent && P.extent.range === "parent" ? Xr(() => ie).toBe(!0).then(de) : de(), () => P.hidden ? null : Oe(
      "div",
      {
        ref: X,
        "data-id": P.id,
        class: [
          "vue-flow__node",
          `vue-flow__node-${le.value === !1 ? "default" : P.type || "default"}`,
          {
            [n.value]: D.value,
            dragging: we?.value,
            draggable: D.value,
            selected: P.selected,
            selectable: L.value,
            parent: P.isParent
          },
          Se.value
        ],
        style: {
          visibility: ie.value ? "visible" : "hidden",
          zIndex: P.computedPosition.z ?? re.value,
          transform: `translate(${P.computedPosition.x}px,${P.computedPosition.y}px)`,
          pointerEvents: ee.value ? "all" : "none",
          ...ae.value
        },
        tabIndex: Q.value ? 0 : void 0,
        role: Q.value ? "group" : void 0,
        "aria-describedby": k.value ? void 0 : `${vc}-${t}`,
        "aria-label": P.ariaLabel,
        "aria-roledescription": "node",
        ...P.domAttributes,
        onMouseenter: $e,
        onMousemove: me,
        onMouseleave: ge,
        onContextmenu: g,
        onClick: h,
        onDblclick: x,
        onKeydown: p
      },
      [
        Oe(le.value === !1 ? d.value.default : le.value, {
          id: P.id,
          type: P.type,
          data: P.data,
          events: { ...P.events, ...G },
          selected: P.selected,
          resizing: P.resizing,
          dragging: we.value,
          connectable: F.value,
          position: P.computedPosition,
          dimensions: P.dimensions,
          isValidTargetPos: P.isValidTargetPos,
          isValidSourcePos: P.isValidSourcePos,
          parent: P.parentNode,
          parentNodeId: P.parentNode,
          zIndex: P.computedPosition.z ?? re.value,
          targetPosition: P.targetPosition,
          sourcePosition: P.sourcePosition,
          label: P.label,
          dragHandle: P.dragHandle,
          onUpdateNodeInternals: ke
        })
      ]
    );
    function de() {
      const f = P.computedPosition, { computedPosition: _, position: b } = Ds(
        P,
        I.value ? ar(f, $.value) : f,
        s.error,
        v.value,
        ce.value
      );
      (P.computedPosition.x !== _.x || P.computedPosition.y !== _.y) && (P.computedPosition = { ...P.computedPosition, ..._ }), (P.position.x !== b.x || P.position.y !== b.y) && (P.position = b);
    }
    function ke() {
      X.value && u([{ id: e.id, nodeElement: X.value, forceUpdate: !0 }]);
    }
    function $e(f) {
      we?.value || T.mouseEnter({ event: f, node: P });
    }
    function me(f) {
      we?.value || T.mouseMove({ event: f, node: P });
    }
    function ge(f) {
      we?.value || T.mouseLeave({ event: f, node: P });
    }
    function g(f) {
      return T.contextMenu({ event: f, node: P });
    }
    function x(f) {
      return T.doubleClick({ event: f, node: P });
    }
    function h(f) {
      L.value && (!o.value || !D.value || V.value > 0) && rs(
        P,
        r.value,
        a,
        l,
        i,
        !1,
        X.value
      ), T.click({ event: f, node: P });
    }
    function p(f) {
      if (!(os(f) || k.value))
        if (yc.includes(f.key) && L.value) {
          const _ = f.key === "Escape";
          rs(
            P,
            r.value,
            a,
            l,
            i,
            _,
            X.value
          );
        } else D.value && P.selected && Zn[f.key] && (f.preventDefault(), C.value = `Moved selected node ${f.key.replace("Arrow", "").toLowerCase()}. New position, x: ${~~P.position.x}, y: ${~~P.position.y}`, W(
          {
            x: Zn[f.key].x,
            y: Zn[f.key].y
          },
          f.shiftKey
        ));
    }
  }
}), B0 = V0, z0 = {
  height: "0",
  width: "0"
}, H0 = {
  name: "EdgeLabelRenderer",
  compatConfig: { MODE: 3 }
}, L0 = /* @__PURE__ */ He({
  ...H0,
  setup(e) {
    const { viewportRef: t } = Le(), n = Re(() => {
      var o;
      return (o = t.value) == null ? void 0 : o.getElementsByClassName("vue-flow__edge-labels")[0];
    });
    return (o, i) => (A(), z("svg", null, [
      (A(), z("foreignObject", z0, [
        (A(), We(df, {
          to: n.value,
          disabled: !n.value
        }, [
          Ue(o.$slots, "default")
        ], 8, ["to", "disabled"]))
      ]))
    ]));
  }
});
function F0(e = { includeHiddenNodes: !1 }) {
  const { nodes: t } = Le();
  return ve(() => {
    if (t.value.length === 0)
      return !1;
    for (const n of t.value)
      if ((e.includeHiddenNodes || !n.hidden) && (n?.handleBounds === void 0 || n.dimensions.width === 0 || n.dimensions.height === 0))
        return !1;
    return !0;
  });
}
const U0 = { class: "vue-flow__nodes vue-flow__container" }, G0 = {
  name: "Nodes",
  compatConfig: { MODE: 3 }
}, Y0 = /* @__PURE__ */ He({
  ...G0,
  setup(e) {
    const { getNodes: t, updateNodeDimensions: n, emits: o } = Le(), i = F0(), r = ye();
    return Me(
      i,
      (s) => {
        s && xt(() => {
          o.nodesInitialized(t.value);
        });
      },
      { immediate: !0 }
    ), Ft(() => {
      r.value = new ResizeObserver((s) => {
        const l = s.map((a) => ({
          id: a.target.getAttribute("data-id"),
          nodeElement: a.target,
          forceUpdate: !0
        }));
        xt(() => n(l));
      });
    }), Qi(() => {
      var s;
      return (s = r.value) == null ? void 0 : s.disconnect();
    }), (s, l) => (A(), z("div", U0, [
      r.value ? (A(!0), z(pe, { key: 0 }, Ve(se(t), (a, u, c, d) => {
        const v = [a.id];
        if (d && d.key === a.id && ch(d, v))
          return d;
        const y = (A(), We(se(B0), {
          id: a.id,
          key: a.id,
          "resize-observer": r.value
        }, null, 8, ["id", "resize-observer"]));
        return y.memo = v, y;
      }, l, 0), 128)) : fe("", !0)
    ]));
  }
});
function W0() {
  const { emits: e } = Le();
  Ft(() => {
    if (Pc()) {
      const t = document.querySelector(".vue-flow__pane");
      t && window.getComputedStyle(t).zIndex !== "1" && e.error(new Qe(je.MISSING_STYLES));
    }
  });
}
const X0 = /* @__PURE__ */ E("div", { class: "vue-flow__edge-labels" }, null, -1), K0 = {
  name: "VueFlow",
  compatConfig: { MODE: 3 }
}, j0 = /* @__PURE__ */ He({
  ...K0,
  props: {
    id: {},
    modelValue: {},
    nodes: {},
    edges: {},
    edgeTypes: {},
    nodeTypes: {},
    connectionMode: {},
    connectionLineType: {},
    connectionLineStyle: { default: void 0 },
    connectionLineOptions: { default: void 0 },
    connectionRadius: {},
    isValidConnection: { type: [Function, null], default: void 0 },
    deleteKeyCode: { default: void 0 },
    selectionKeyCode: { type: [Boolean, null], default: void 0 },
    multiSelectionKeyCode: { default: void 0 },
    zoomActivationKeyCode: { default: void 0 },
    panActivationKeyCode: { default: void 0 },
    snapToGrid: { type: Boolean, default: void 0 },
    snapGrid: {},
    onlyRenderVisibleElements: { type: Boolean, default: void 0 },
    edgesUpdatable: { type: [Boolean, String], default: void 0 },
    nodesDraggable: { type: Boolean, default: void 0 },
    nodesConnectable: { type: Boolean, default: void 0 },
    nodeDragThreshold: {},
    elementsSelectable: { type: Boolean, default: void 0 },
    selectNodesOnDrag: { type: Boolean, default: void 0 },
    panOnDrag: { type: [Boolean, Array], default: void 0 },
    minZoom: {},
    maxZoom: {},
    defaultViewport: {},
    translateExtent: {},
    nodeExtent: {},
    defaultMarkerColor: {},
    zoomOnScroll: { type: Boolean, default: void 0 },
    zoomOnPinch: { type: Boolean, default: void 0 },
    panOnScroll: { type: Boolean, default: void 0 },
    panOnScrollSpeed: {},
    panOnScrollMode: {},
    paneClickDistance: {},
    zoomOnDoubleClick: { type: Boolean, default: void 0 },
    preventScrolling: { type: Boolean, default: void 0 },
    selectionMode: {},
    edgeUpdaterRadius: {},
    fitViewOnInit: { type: Boolean, default: void 0 },
    connectOnClick: { type: Boolean, default: void 0 },
    applyDefault: { type: Boolean, default: void 0 },
    autoConnect: { type: [Boolean, Function], default: void 0 },
    noDragClassName: {},
    noWheelClassName: {},
    noPanClassName: {},
    defaultEdgeOptions: {},
    elevateEdgesOnSelect: { type: Boolean, default: void 0 },
    elevateNodesOnSelect: { type: Boolean, default: void 0 },
    disableKeyboardA11y: { type: Boolean, default: void 0 },
    edgesFocusable: { type: Boolean, default: void 0 },
    nodesFocusable: { type: Boolean, default: void 0 },
    autoPanOnConnect: { type: Boolean, default: void 0 },
    autoPanOnNodeDrag: { type: Boolean, default: void 0 },
    autoPanSpeed: {}
  },
  emits: ["nodesChange", "edgesChange", "nodesInitialized", "paneReady", "init", "updateNodeInternals", "error", "connect", "connectStart", "connectEnd", "clickConnectStart", "clickConnectEnd", "moveStart", "move", "moveEnd", "selectionDragStart", "selectionDrag", "selectionDragStop", "selectionContextMenu", "selectionStart", "selectionEnd", "viewportChangeStart", "viewportChange", "viewportChangeEnd", "paneScroll", "paneClick", "paneContextMenu", "paneMouseEnter", "paneMouseMove", "paneMouseLeave", "edgeUpdate", "edgeContextMenu", "edgeMouseEnter", "edgeMouseMove", "edgeMouseLeave", "edgeDoubleClick", "edgeClick", "edgeUpdateStart", "edgeUpdateEnd", "nodeContextMenu", "nodeMouseEnter", "nodeMouseMove", "nodeMouseLeave", "nodeDoubleClick", "nodeClick", "nodeDragStart", "nodeDrag", "nodeDragStop", "miniMapNodeClick", "miniMapNodeDoubleClick", "miniMapNodeMouseEnter", "miniMapNodeMouseMove", "miniMapNodeMouseLeave", "update:modelValue", "update:nodes", "update:edges"],
  setup(e, { expose: t, emit: n }) {
    const o = e, i = Sf(), r = Er(o, "modelValue", n), s = Er(o, "nodes", n), l = Er(o, "edges", n), a = Le(o), u = Sy({ modelValue: r, nodes: s, edges: l }, o, a);
    return Cy(n, a.hooks), x0(), W0(), $n(ur, i), ws(u), t(a), (c, d) => (A(), z("div", {
      ref: se(a).vueFlowRef,
      class: "vue-flow"
    }, [
      Ie(v0, null, {
        default: _t(() => [
          Ie(R0),
          X0,
          Ie(Y0),
          Ue(c.$slots, "zoom-pane")
        ]),
        _: 3
      }),
      Ue(c.$slots, "default"),
      Ie(b0)
    ], 512));
  }
}), Z0 = {
  name: "Panel",
  compatConfig: { MODE: 3 }
}, q0 = /* @__PURE__ */ He({
  ...Z0,
  props: {
    position: {}
  },
  setup(e) {
    const t = e, { userSelectionActive: n } = Le(), o = ve(() => `${t.position}`.split("-"));
    return (i, r) => (A(), z("div", {
      class: Je(["vue-flow__panel", o.value]),
      style: ot({ pointerEvents: se(n) ? "none" : "all" })
    }, [
      Ue(i.$slots, "default")
    ], 6));
  }
});
var Qt = /* @__PURE__ */ ((e) => (e.Lines = "lines", e.Dots = "dots", e))(Qt || {});
const Gc = function({ dimensions: e, size: t, color: n }) {
  return Oe("path", {
    stroke: n,
    "stroke-width": t,
    d: `M${e[0] / 2} 0 V${e[1]} M0 ${e[1] / 2} H${e[0]}`
  });
}, Yc = function({ radius: e, color: t }) {
  return Oe("circle", { cx: e, cy: e, r: e, fill: t });
};
Qt.Lines + "", Qt.Dots + "";
const J0 = {
  [Qt.Dots]: "#81818a",
  [Qt.Lines]: "#eee"
}, Q0 = ["id", "x", "y", "width", "height", "patternTransform"], e_ = {
  key: 2,
  height: "100",
  width: "100"
}, t_ = ["fill"], n_ = ["x", "y", "fill"], o_ = {
  name: "Background",
  compatConfig: { MODE: 3 }
}, i_ = /* @__PURE__ */ He({
  ...o_,
  props: {
    id: {},
    variant: { default: () => Qt.Dots },
    gap: { default: 20 },
    size: { default: 1 },
    lineWidth: { default: 1 },
    patternColor: {},
    color: {},
    bgColor: {},
    height: { default: 100 },
    width: { default: 100 },
    x: { default: 0 },
    y: { default: 0 },
    offset: { default: 0 }
  },
  setup(e) {
    const { id: t, viewport: n } = Le(), o = ve(() => {
      const s = n.value.zoom, [l, a] = Array.isArray(e.gap) ? e.gap : [e.gap, e.gap], u = [l * s || 1, a * s || 1], c = e.size * s, [d, v] = Array.isArray(e.offset) ? e.offset : [e.offset, e.offset], y = [d * s || 1 + u[0] / 2, v * s || 1 + u[1] / 2];
      return {
        scaledGap: u,
        offset: y,
        size: c
      };
    }), i = Re(() => `pattern-${t}${e.id ? `-${e.id}` : ""}`), r = Re(() => e.color || e.patternColor || J0[e.variant || Qt.Dots]);
    return (s, l) => (A(), z("svg", {
      class: "vue-flow__background vue-flow__container",
      style: ot({
        height: `${s.height > 100 ? 100 : s.height}%`,
        width: `${s.width > 100 ? 100 : s.width}%`
      })
    }, [
      Ue(s.$slots, "pattern-container", { id: i.value }, () => [
        E("pattern", {
          id: i.value,
          x: se(n).x % o.value.scaledGap[0],
          y: se(n).y % o.value.scaledGap[1],
          width: o.value.scaledGap[0],
          height: o.value.scaledGap[1],
          patternTransform: `translate(-${o.value.offset[0]},-${o.value.offset[1]})`,
          patternUnits: "userSpaceOnUse"
        }, [
          Ue(s.$slots, "pattern", {}, () => [
            s.variant === se(Qt).Lines ? (A(), We(se(Gc), {
              key: 0,
              size: s.lineWidth,
              color: r.value,
              dimensions: o.value.scaledGap
            }, null, 8, ["size", "color", "dimensions"])) : s.variant === se(Qt).Dots ? (A(), We(se(Yc), {
              key: 1,
              color: r.value,
              radius: o.value.size / 2
            }, null, 8, ["color", "radius"])) : fe("", !0),
            s.bgColor ? (A(), z("svg", e_, [
              E("rect", {
                width: "100%",
                height: "100%",
                fill: s.bgColor
              }, null, 8, t_)
            ])) : fe("", !0)
          ])
        ], 8, Q0)
      ]),
      E("rect", {
        x: s.x,
        y: s.y,
        width: "100%",
        height: "100%",
        fill: `url(#${i.value})`
      }, null, 8, n_),
      Ue(s.$slots, "default", { id: i.value })
    ], 4));
  }
}), r_ = {
  name: "ControlButton",
  compatConfig: { MODE: 3 }
}, s_ = (e, t) => {
  const n = e.__vccOpts || e;
  for (const [o, i] of t)
    n[o] = i;
  return n;
}, l_ = {
  type: "button",
  class: "vue-flow__controls-button"
};
function a_(e, t, n, o, i, r) {
  return A(), z("button", l_, [
    Ue(e.$slots, "default")
  ]);
}
const di = /* @__PURE__ */ s_(r_, [["render", a_]]), u_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 32 32"
}, c_ = /* @__PURE__ */ E("path", { d: "M32 18.133H18.133V32h-4.266V18.133H0v-4.266h13.867V0h4.266v13.867H32z" }, null, -1), d_ = [
  c_
];
function f_(e, t) {
  return A(), z("svg", u_, d_);
}
const h_ = { render: f_ }, p_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 32 5"
}, g_ = /* @__PURE__ */ E("path", { d: "M0 0h32v4.2H0z" }, null, -1), v_ = [
  g_
];
function m_(e, t) {
  return A(), z("svg", p_, v_);
}
const y_ = { render: m_ }, __ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 32 30"
}, w_ = /* @__PURE__ */ E("path", { d: "M3.692 4.63c0-.53.4-.938.939-.938h5.215V0H4.708C2.13 0 0 2.054 0 4.63v5.216h3.692V4.631zM27.354 0h-5.2v3.692h5.17c.53 0 .984.4.984.939v5.215H32V4.631A4.624 4.624 0 0 0 27.354 0zm.954 24.83c0 .532-.4.94-.939.94h-5.215v3.768h5.215c2.577 0 4.631-2.13 4.631-4.707v-5.139h-3.692v5.139zm-23.677.94a.919.919 0 0 1-.939-.94v-5.138H0v5.139c0 2.577 2.13 4.707 4.708 4.707h5.138V25.77H4.631z" }, null, -1), b_ = [
  w_
];
function x_(e, t) {
  return A(), z("svg", __, b_);
}
const S_ = { render: x_ }, E_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 25 32"
}, C_ = /* @__PURE__ */ E("path", { d: "M21.333 10.667H19.81V7.619C19.81 3.429 16.38 0 12.19 0 8 0 4.571 3.429 4.571 7.619v3.048H3.048A3.056 3.056 0 0 0 0 13.714v15.238A3.056 3.056 0 0 0 3.048 32h18.285a3.056 3.056 0 0 0 3.048-3.048V13.714a3.056 3.056 0 0 0-3.048-3.047zM12.19 24.533a3.056 3.056 0 0 1-3.047-3.047 3.056 3.056 0 0 1 3.047-3.048 3.056 3.056 0 0 1 3.048 3.048 3.056 3.056 0 0 1-3.048 3.047zm4.724-13.866H7.467V7.619c0-2.59 2.133-4.724 4.723-4.724 2.591 0 4.724 2.133 4.724 4.724v3.048z" }, null, -1), N_ = [
  C_
];
function k_(e, t) {
  return A(), z("svg", E_, N_);
}
const T_ = { render: k_ }, M_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 25 32"
}, I_ = /* @__PURE__ */ E("path", { d: "M21.333 10.667H19.81V7.619C19.81 3.429 16.38 0 12.19 0c-4.114 1.828-1.37 2.133.305 2.438 1.676.305 4.42 2.59 4.42 5.181v3.048H3.047A3.056 3.056 0 0 0 0 13.714v15.238A3.056 3.056 0 0 0 3.048 32h18.285a3.056 3.056 0 0 0 3.048-3.048V13.714a3.056 3.056 0 0 0-3.048-3.047zM12.19 24.533a3.056 3.056 0 0 1-3.047-3.047 3.056 3.056 0 0 1 3.047-3.048 3.056 3.056 0 0 1 3.048 3.048 3.056 3.056 0 0 1-3.048 3.047z" }, null, -1), $_ = [
  I_
];
function P_(e, t) {
  return A(), z("svg", M_, $_);
}
const A_ = { render: P_ }, D_ = {
  name: "Controls",
  compatConfig: { MODE: 3 }
}, O_ = /* @__PURE__ */ He({
  ...D_,
  props: {
    showZoom: { type: Boolean, default: !0 },
    showFitView: { type: Boolean, default: !0 },
    showInteractive: { type: Boolean, default: !0 },
    fitViewParams: {},
    position: { default: () => gc.BottomLeft }
  },
  emits: ["zoomIn", "zoomOut", "fitView", "interactionChange"],
  setup(e, { emit: t }) {
    const {
      nodesDraggable: n,
      nodesConnectable: o,
      elementsSelectable: i,
      setInteractive: r,
      zoomIn: s,
      zoomOut: l,
      fitView: a,
      viewport: u,
      minZoom: c,
      maxZoom: d
    } = Le(), v = Re(() => n.value || o.value || i.value), y = Re(() => u.value.zoom <= c.value), k = Re(() => u.value.zoom >= d.value);
    function C() {
      s(), t("zoomIn");
    }
    function I() {
      l(), t("zoomOut");
    }
    function $() {
      a(e.fitViewParams), t("fitView");
    }
    function V() {
      r(!v.value), t("interactionChange", !v.value);
    }
    return (S, N) => (A(), We(se(q0), {
      class: "vue-flow__controls",
      position: S.position
    }, {
      default: _t(() => [
        Ue(S.$slots, "top"),
        S.showZoom ? (A(), z(pe, { key: 0 }, [
          Ue(S.$slots, "control-zoom-in", {}, () => [
            Ie(di, {
              class: "vue-flow__controls-zoomin",
              disabled: k.value,
              onClick: C
            }, {
              default: _t(() => [
                Ue(S.$slots, "icon-zoom-in", {}, () => [
                  (A(), We(Ln(se(h_))))
                ])
              ]),
              _: 3
            }, 8, ["disabled"])
          ]),
          Ue(S.$slots, "control-zoom-out", {}, () => [
            Ie(di, {
              class: "vue-flow__controls-zoomout",
              disabled: y.value,
              onClick: I
            }, {
              default: _t(() => [
                Ue(S.$slots, "icon-zoom-out", {}, () => [
                  (A(), We(Ln(se(y_))))
                ])
              ]),
              _: 3
            }, 8, ["disabled"])
          ])
        ], 64)) : fe("", !0),
        S.showFitView ? Ue(S.$slots, "control-fit-view", { key: 1 }, () => [
          Ie(di, {
            class: "vue-flow__controls-fitview",
            onClick: $
          }, {
            default: _t(() => [
              Ue(S.$slots, "icon-fit-view", {}, () => [
                (A(), We(Ln(se(S_))))
              ])
            ]),
            _: 3
          })
        ]) : fe("", !0),
        S.showInteractive ? Ue(S.$slots, "control-interactive", { key: 2 }, () => [
          S.showInteractive ? (A(), We(di, {
            key: 0,
            class: "vue-flow__controls-interactive",
            onClick: V
          }, {
            default: _t(() => [
              v.value ? Ue(S.$slots, "icon-unlock", { key: 0 }, () => [
                (A(), We(Ln(se(A_))))
              ]) : fe("", !0),
              v.value ? fe("", !0) : Ue(S.$slots, "icon-lock", { key: 1 }, () => [
                (A(), We(Ln(se(T_))))
              ])
            ]),
            _: 3
          })) : fe("", !0)
        ]) : fe("", !0),
        Ue(S.$slots, "default")
      ]),
      _: 3
    }, 8, ["position"]));
  }
}), R_ = ["title"], V_ = ["src"], B_ = {
  key: 2,
  class: "wf-fallback-icon"
}, z_ = { class: "node-name" }, H_ = {
  __name: "CanvasNodeDefault",
  props: ["id", "data", "selected"],
  setup(e) {
    const t = e, n = ye(!1), o = ve(() => ({ node: !0, selected: t.selected, success: t.data.state === "COMPLETED", error: t.data.state === "FAILED", running: t.data.state === "RUNNING", waiting: t.data.state?.startsWith("WAITING"), skipped: t.data.state === "SKIPPED", trigger: t.data.component === "core.trigger" }));
    return (i, r) => (A(), z("div", {
      class: Je(o.value),
      title: e.data.error || e.data.label
    }, [
      e.data.component !== "core.trigger" ? (A(), We(se(io), {
        key: 0,
        type: "target",
        position: se(he).Left
      }, null, 8, ["position"])) : fe("", !0),
      e.data.icon && !n.value ? (A(), z("img", {
        key: 1,
        src: e.data.icon,
        alt: "",
        onError: r[0] || (r[0] = (s) => n.value = !0)
      }, null, 40, V_)) : (A(), z("span", B_, "◇")),
      E("span", z_, te(e.data.label), 1),
      E("small", null, te(e.data.stateLabel || e.data.subtitle), 1),
      (A(!0), z(pe, null, Ve(e.data.outputs, (s, l) => (A(), z(pe, { key: l }, [
        Ie(se(io), {
          type: "source",
          id: String(l),
          position: se(he).Right,
          style: ot({ top: `${(l + 1) / (e.data.outputs.length + 1) * 100}%` })
        }, null, 8, ["id", "position", "style"]),
        e.data.outputs.length > 1 ? (A(), z("span", {
          key: 0,
          class: "port-label",
          style: ot({ top: `${(l + 1) / (e.data.outputs.length + 1) * 100}%` })
        }, te(s), 5)) : fe("", !0)
      ], 64))), 128))
    ], 10, R_));
  }
}, L_ = ["id"], F_ = /* @__PURE__ */ He({
  __name: "CanvasArrowHeadMarker",
  props: {
    id: {}
  },
  setup(e) {
    return (t, n) => (A(), z("svg", null, [
      E("defs", null, [
        E("marker", {
          id: e.id,
          viewBox: "-10 -10 20 20",
          refX: "0",
          refY: "0",
          markerWidth: "12.5",
          markerHeight: "12.5",
          markerUnits: "strokeWidth",
          orient: "auto-start-reverse"
        }, [...n[0] || (n[0] = [
          E("polyline", {
            "stroke-linecap": "round",
            "stroke-linejoin": "round",
            points: "-5,-4 0,0 -5,4 -5,-4",
            "stroke-width": "2",
            stroke: "context-stroke",
            fill: "context-stroke"
          }, null, -1)
        ])], 8, L_)
      ])
    ]));
  }
}), ba = { Main: "main" }, U_ = 130, xa = 40, Sa = 16, G_ = 20, Y_ = (e, t) => e - G_ > t;
function W_(e, {
  connectionType: t = ba.Main,
  useBezierPath: n = !1
} = {}) {
  const { targetX: o, targetY: i, sourceX: r, sourceY: s, sourcePosition: l, targetPosition: a } = e, u = s === i;
  if (n || !Y_(r, o) || t !== ba.Main) {
    const k = Rs(e);
    return {
      segments: [k],
      labelPosition: [k[1], k[2]],
      isConnectorStraight: u
    };
  }
  const c = (r + o) / 2, d = s + U_, v = Lo({
    sourceX: r,
    sourceY: s,
    targetX: c,
    targetY: d,
    sourcePosition: l,
    targetPosition: he.Right,
    borderRadius: Sa,
    offset: xa
  }), y = Lo({
    sourceX: c,
    sourceY: d,
    targetX: o,
    targetY: i,
    sourcePosition: he.Left,
    targetPosition: a,
    borderRadius: Sa,
    offset: xa
  });
  return {
    segments: [v, y],
    labelPosition: [c, d],
    isConnectorStraight: u
  };
}
const X_ = {
  __name: "WorkflowEdge",
  props: [
    "id",
    "sourceX",
    "sourceY",
    "targetX",
    "targetY",
    "sourcePosition",
    "targetPosition",
    "data",
    "selected"
  ],
  setup(e) {
    const t = e, n = ve(() => W_(t));
    return (o, i) => (A(), z(pe, null, [
      (A(!0), z(pe, null, Ve(n.value.segments, (r, s) => (A(), We(se(jo), {
        key: s,
        id: `${e.id}-${s}`,
        path: r[0],
        "marker-end": s === n.value.segments.length - 1 ? "url(#workflow-arrow)" : void 0,
        class: Je({ traversed: e.data?.traversed, selected: e.selected })
      }, null, 8, ["id", "path", "marker-end", "class"]))), 128)),
      e.data?.label ? (A(), We(se(L0), { key: 0 }, {
        default: _t(() => [
          E("span", {
            class: "edge-label",
            style: ot({
              transform: `translate(-50%,-50%) translate(${n.value.labelPosition[0]}px,${n.value.labelPosition[1]}px)`
            })
          }, te(e.data.label), 5)
        ]),
        _: 1
      })) : fe("", !0)
    ], 64));
  }
}, K_ = {
  key: 0,
  class: "wf-error",
  role: "alert"
}, j_ = { class: "wf-list-heading" }, Z_ = { class: "wf-file-actions" }, q_ = { class: "wf-list" }, J_ = ["onClick"], Q_ = { key: 0 }, ew = { class: "wf-toolbar" }, tw = ["disabled"], nw = {
  key: 0,
  class: "wf-enabled"
}, ow = ["disabled"], iw = ["value"], rw = ["disabled"], sw = ["disabled"], lw = ["disabled"], aw = ["disabled"], uw = {
  key: 0,
  class: "wf-update-panel",
  role: "alertdialog",
  "aria-label": "Удаление процесса"
}, cw = ["disabled"], dw = ["disabled"], fw = {
  key: 1,
  class: "wf-update-panel",
  open: ""
}, hw = {
  key: 0,
  class: "wf-hint"
}, pw = { class: "wf-merge-values" }, gw = ["onUpdate:modelValue", "disabled", "aria-label"], vw = ["disabled"], mw = {
  key: 0,
  class: "wf-hint"
}, yw = ["disabled"], _w = {
  key: 2,
  class: "wf-debug-banner"
}, ww = { key: 0 }, bw = {
  key: 3,
  class: "wf-simulation-cleanup"
}, xw = { class: "wf-workspace" }, Sw = {
  key: 0,
  class: "wf-catalog"
}, Ew = ["onClick"], Cw = ["src"], Nw = { class: "wf-catalog-title" }, kw = { key: 0 }, Tw = { class: "wf-file-actions" }, Mw = { class: "wf-canvas" }, Iw = { class: "wf-inspector" }, $w = ["src"], Pw = {
  key: 0,
  class: "wf-hint"
}, Aw = { class: "wf-hint" }, Dw = { key: 0 }, Ow = { key: 1 }, Rw = { key: 2 }, Vw = { key: 3 }, Bw = ["value"], zw = ["value", "onChange"], Hw = {
  value: "",
  disabled: ""
}, Lw = ["value"], Fw = ["value"], Uw = ["aria-label", "value", "onChange"], Gw = ["value"], Yw = ["checked", "onChange"], Ww = ["value", "onChange"], Xw = ["type", "value", "onChange"], Kw = ["value", "onChange"], jw = {
  key: 5,
  class: "wf-trigger-action"
}, Zw = ["checked"], qw = ["onUpdate:modelValue"], Jw = ["onUpdate:modelValue"], Qw = ["value"], eb = { key: 0 }, tb = ["value", "onChange"], nb = { key: 1 }, ob = ["value", "onChange"], ib = { key: 2 }, rb = ["onUpdate:modelValue"], sb = ["onClick"], lb = ["value"], ab = ["value"], ub = ["checked"], cb = ["checked"], db = { key: 0 }, fb = { open: "" }, hb = { open: "" }, pb = { open: "" }, gb = {
  key: 1,
  class: "wf-empty"
}, vb = ["onClick"], mb = { key: 0 }, yb = { key: 0 }, _b = ["onClick"], wb = {
  key: 0,
  class: "wf-context-entry"
}, bb = {
  key: 3,
  class: "wf-modal-backdrop"
}, xb = {
  class: "wf-input-picker",
  role: "dialog",
  "aria-modal": "true",
  "aria-label": "Импорт процесса"
}, Sb = ["onUpdate:modelValue"], Eb = ["value"], Cb = ["onUpdate:modelValue"], Nb = ["value"], kb = { key: 0 }, Tb = ["disabled"], Mb = {
  key: 4,
  class: "wf-modal-backdrop"
}, Ib = {
  class: "wf-input-picker",
  role: "dialog",
  "aria-modal": "true",
  "aria-label": "Проверка шага"
}, $b = {
  class: "wf-input-picker",
  role: "dialog",
  "aria-modal": "true",
  "aria-label": "Вход симуляции"
}, Pb = ["value"], Ab = { class: "wf-input-search" }, Db = { key: 0 }, Ob = { class: "wf-input-results" }, Rb = ["onClick"], Vb = { key: 0 }, Bb = ["disabled"], zb = {
  __name: "Editor",
  setup(e) {
    const t = globalThis.SecretaryI18n?.t || ((M) => M), n = ye([]), o = ye([]), i = ye([]), r = ye(null), s = ye(null), l = ye(null), a = ye(""), u = ye(""), c = ye(!1), d = ye(""), v = ye(""), y = ye(""), k = ye([]), C = ye(!1), I = ye(null), $ = ye(""), V = ye(""), S = ye("parameters"), N = ye("{}"), Y = ye(null), Z = ye(!1), q = ye({}), X = ye(!1), oe = ye(null), J = ye(null), W = ye(null), P = ye({ plugins: {}, bindings: {} }), ce = ye(!1), T = ye("{}"), G = ye(""), D = ye("{}"), { fitView: L, setViewport: F, getViewport: Q } = Le();
    let ee, ie, le, we, Se = [], ae = [], re = !1, de = Promise.resolve(), ke = !1;
    const $e = {
      WAITING_EFFECT: "Ожидает проверки внешнего действия",
      WAITING_CHILDREN: "Ожидает дочерние процессы",
      STARTED: "Запуск",
      REVIEW_EDIT: "Контекст отредактирован",
      REVIEW_DECISION: "Решение пользователя",
      TRANSITION: "Переход",
      NATIVE_DECISION: "Решение из карточки",
      ERROR_HANDLED: "Ошибка обработана",
      PENDING: "В очереди",
      BLOCKED: "Ожидает предшественников",
      RUNNING: "Выполняется",
      RETRY: "Повтор",
      WAITING_REVIEW: "Ожидает Review",
      WAITING_TIME: "Ожидает времени",
      WAITING_MAIL: "Ожидает отправки письма",
      OPTIONAL_SKIPPED: "Опциональный компонент пропущен",
      MAIL_QUEUED: "Письмо в очереди",
      MAIL_DISPATCHING: "Отправка письма",
      MAIL_SENT: "Письмо отправлено",
      MAIL_UNKNOWN: "Исход отправки неизвестен",
      MAIL_FAILED: "Ошибка отправки",
      MAIL_SENT_AFTER_CANCEL: "Письмо отправлено после отмены",
      WAITING_PLUGIN: "Ожидает плагин",
      WAITING: "Ожидание",
      COMPLETED: "Завершено",
      SKIPPED: "Пропущено",
      FAILED: "Ошибка",
      CANCELLED: "Отменено",
      REJECTED: "Отклонено"
    }, me = (M) => t($e[M] || M || "");
    async function ge(M, m = {}) {
      const w = await fetch("/api/v1/" + M, {
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        ...m
      });
      let K;
      try {
        K = await w.json();
      } catch {
        K = {};
      }
      if (!w.ok) throw Error(K.detail || `${w.status}`);
      return K;
    }
    async function g(M) {
      u.value = "";
      try {
        return await M();
      } catch (m) {
        u.value = m.message;
      }
    }
    const x = ve(
      () => o.value.filter(
        (M) => !M.hidden && (!V.value || `${M.name} ${M.source_label || ""} ${M.id}`.toLowerCase().includes(V.value.toLowerCase()))
      )
    ), h = ve(
      () => o.value.filter(
        (M) => M.package_id === "confluence_resources" && M.id.endsWith(":publish_page")
      )
    ), p = ve(
      () => Object.fromEntries(o.value.map((M) => [M.id, M]))
    ), f = ve(
      () => s.value?.nodes.find((M) => M.id === a.value)
    ), _ = ve(
      () => Object.entries(
        p.value[f.value?.type]?.parameters_schema?.properties || {}
      ).filter(
        ([M]) => f.value?.type !== "core.trigger" || !["action", "object_types"].includes(M)
      )
    );
    function b(M) {
      const m = i.value[Number(M)];
      if (!m) return;
      ut();
      const { package_id: w, capability_id: K, component_id: be, component_version: wn } = m;
      Object.assign(f.value.parameters, {
        package_id: w,
        capability_id: K,
        component_id: be,
        component_version: wn
      }), f.value.parameters.config ||= {}, N.value = Ge(f.value.parameters), ct();
    }
    const B = [
      ["equals", "Равно"],
      ["not_equals", "Не равно"],
      ["contains", "Содержит"],
      ["not_contains", "Не содержит"],
      ["starts_with", "Начинается с"],
      ["ends_with", "Заканчивается на"],
      ["matches", "Соответствует шаблону (regex)"],
      ["exists", "Задано"],
      ["not_exists", "Не задано"],
      ["greater", "Больше"],
      ["greater_or_equal", "Больше или равно"],
      ["less", "Меньше"],
      ["less_or_equal", "Меньше или равно"],
      ["in", "В списке (JSON)"],
      ["not_in", "Не в списке (JSON)"],
      ["is_me", "Это я"]
    ];
    function O() {
      N.value = Ge(f.value.parameters), ct();
    }
    function R(M) {
      ut(), M ? f.value.parameters.action = {
        id: "action-" + crypto.randomUUID().slice(0, 8),
        label: f.value.name || "Запустить процесс",
        checks: []
      } : delete f.value.parameters.action, O();
    }
    function U() {
      ut();
      const M = f.value.parameters.action;
      M.checks ||= [], M.checks.push({
        path: "title",
        operator: "contains",
        value: "",
        ignore_case: !0
      }), O();
    }
    function H(M) {
      ut(), f.value.parameters.action.checks.splice(M, 1), O();
    }
    function j(M, m) {
      g(() => {
        if (ut(), ["in", "not_in"].includes(M.operator) || typeof M.value == "object")
          M.value = JSON.parse(m);
        else if (typeof M.value == "number") {
          const w = Number(m);
          if (!m.trim() || !Number.isFinite(w)) throw Error("Укажите число");
          M.value = w;
        } else if (typeof M.value == "boolean") {
          if (!["true", "false"].includes(m))
            throw Error("Укажите true или false");
          M.value = m === "true";
        } else M.value = m;
        O();
      });
    }
    function ne(M, m) {
      ut(), M.value = { string: "", number: 0, boolean: !1, object: [] }[m], O();
    }
    function xe(M, m) {
      const w = f.value.parameters[M];
      return m.type === "string" ? w || "" : Ge(w);
    }
    function Ce(M, m, w) {
      g(() => {
        ut();
        let K = w;
        m.type === "boolean" ? K = w : m.type === "number" || m.type === "integer" ? K = Number(w) : m.type !== "string" && (K = JSON.parse(w)), f.value.parameters[M] = K, M === "object_type" && delete f.value.parameters.object_types, N.value = Ge(f.value.parameters), ct();
      });
    }
    const Ne = ve(
      () => l.value?.steps.find((M) => M.node_id === a.value)
    ), et = ve(
      () => Y.value === null ? null : l.value?.history[Y.value]
    ), Ze = ve(
      () => s.value?.nodes.filter((M) => M.type === "core.trigger") || []
    );
    function yt(M) {
      if (!M || M.type === "core.finish") return [];
      const m = [...p.value[M.type]?.outputs || ["Далее"]];
      return (M.settings?.on_error || M.parameters?.on_error) === "branch" && m.push("Ошибка"), m;
    }
    function gt(M) {
      return s.value?.nodes.find((m) => m.id === M)?.name || M;
    }
    function Mt(M, m) {
      l.value || (ut(), (f.value.settings ??= {})[M] = m, ct());
    }
    const Zo = ve(
      () => s.value?.nodes.map((M) => {
        const m = l.value?.steps.find((K) => K.node_id === M.id), w = p.value[M.type] || M.component_snapshot || {};
        return {
          id: M.id,
          type: "workflow",
          position: { x: M.position[0], y: M.position[1] },
          data: {
            label: M.name,
            component: M.type,
            icon: w.icon,
            outputs: yt(M),
            state: m?.state,
            stateLabel: me(m?.state),
            error: m?.error,
            subtitle: w.name || M.type
          },
          selected: M.id === a.value,
          draggable: !l.value
        };
      }) || []
    ), at = ve(() => {
      const M = [];
      for (const [m, w] of Object.entries(s.value?.connections || {}))
        for (const [K, be] of (w.main || []).entries())
          for (const wn of be) {
            const vd = l.value?.history.some(
              (so) => so.kind === "transition" && so.data.from === m && so.data.to === wn.node
            );
            M.push({
              id: `${m}:${K}:${wn.node}`,
              type: "workflow",
              source: m,
              target: wn.node,
              sourceHandle: String(K),
              data: {
                traversed: vd,
                label: yt(s.value.nodes.find((so) => so.id === m))[K]
              }
            });
          }
      return M;
    }), vt = ve(
      () => et.value?.data || {
        input: Ne.value?.input,
        output: Ne.value?.output,
        changes: l.value?.history.filter((M) => M.step_id === Ne.value?.id).flatMap((M) => M.data.changes || [])
      }
    ), Ge = (M) => JSON.stringify(M ?? null, null, 2), _n = (M) => JSON.parse(JSON.stringify(M));
    function Bs() {
      const M = document.querySelector('[data-panel="workflows"]');
      M && M.click(), document.body.classList.add("workflow-settings");
    }
    function zs() {
      return JSON.stringify({
        definition_id: r.value?.id || null,
        run_id: l.value?.id || null,
        view: {
          debug: !!l.value,
          node: a.value,
          inspector: S.value,
          viewport: Q()
        }
      });
    }
    function Hs() {
      ke && fetch("/api/v1/admin/workflow-session", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        credentials: "same-origin",
        body: zs(),
        keepalive: !0
      }).catch(() => {
      });
    }
    function Gt() {
      ke && (clearTimeout(we), we = setTimeout(
        () => ge("admin/workflow-session", {
          method: "PUT",
          body: zs()
        }).catch((M) => u.value = M.message),
        250
      ));
    }
    async function Rn() {
      const [M, m] = await Promise.all([
        ge("admin/workflows"),
        ge("admin/workflow-components")
      ]);
      n.value = M.items, o.value = m.items, i.value = m.optional_targets || [];
    }
    async function Yt(M, m = null, w = {}) {
      await g(async () => {
        r.value = await ge(`admin/workflows/${encodeURIComponent(M)}`), q.value = {}, X.value = !1, l.value = m ? await ge(`admin/workflow-runs/${m}`) : null, s.value = _n(l.value?.graph || r.value.draft), a.value = w.node || "", S.value = w.inspector || "parameters", Y.value = null, Se = [], ae = [], await xt(), w.viewport ? F(w.viewport) : L({ padding: 0.2 }), Gt();
      });
    }
    function ut() {
      re || l.value || (Se.push(JSON.stringify(s.value)), Se.length > 50 && Se.shift(), ae = []);
    }
    function ct() {
      d.value = "", clearTimeout(le), le = setTimeout(() => It(!1), 600);
    }
    async function It(M = !0) {
      if (!r.value || l.value) return;
      const m = r.value.id, w = _n(s.value);
      de = de.catch(() => {
      }).then(async () => {
        const K = r.value;
        if (!K || K.id !== m) return;
        const be = await ge(`admin/workflows/${encodeURIComponent(m)}`, {
          method: "PUT",
          body: JSON.stringify({
            name: K.name,
            description: K.description,
            enabled: K.enabled,
            revision: K.draft_revision,
            graph: w
          })
        });
        r.value?.id === m && (r.value.draft_revision = be.draft_revision, r.value.pending_update = be.pending_update, d.value = t("Сохранено"));
      });
      try {
        await de;
      } catch (K) {
        if (u.value = K.message, M) throw K;
      }
    }
    async function Wc() {
      await g(async () => {
        clearTimeout(le), await It(), q.value = {};
      });
    }
    function Xc(M) {
      return {
        "/draft/graph": "Граф черновика целиком",
        "/published/graph": "Опубликованный граф целиком"
      }[M.path] || M.path;
    }
    async function Ls() {
      const M = r.value, m = await ge(
        `admin/workflows/${encodeURIComponent(M.id)}/preview-update`,
        {
          method: "POST",
          body: JSON.stringify({
            revision: M.draft_revision,
            update_id: M.pending_update.id,
            resolutions: q.value
          })
        }
      );
      return r.value.pending_update = m, m;
    }
    async function Kc() {
      await g(async () => {
        c.value = !0, clearTimeout(le), await It(), await Ls();
      }), c.value = !1;
    }
    async function jc() {
      await g(async () => {
        if (c.value = !0, clearTimeout(le), await It(), (await Ls()).unresolved > 0) {
          u.value = "Выберите версии для всех конфликтов. Если изменились связи между шагами, выберите граф целиком.";
          return;
        }
        const m = r.value;
        await ge(`admin/workflows/${encodeURIComponent(m.id)}/resolve-update`, {
          method: "POST",
          body: JSON.stringify({
            revision: m.draft_revision,
            update_id: m.pending_update.id,
            resolutions: q.value
          })
        }), await Yt(m.id);
      }), c.value = !1;
    }
    async function Zc() {
      await g(async () => {
        c.value = !0, clearTimeout(le), await de.catch(() => {
        }), await ge(`admin/workflows/${encodeURIComponent(r.value.id)}`, {
          method: "DELETE"
        }), r.value = null, s.value = null, l.value = null, X.value = !1, Gt(), await Rn();
      }), c.value = !1;
    }
    async function qc() {
      await g(async () => {
        c.value = !0, await It();
        const M = await ge(`admin/workflows/${r.value.id}/publish`, {
          method: "POST",
          body: JSON.stringify({ revision: r.value.draft_revision })
        });
        r.value.published_version = M.version, d.value = `${t("Опубликована версия")} ${M.version}`;
      }), c.value = !1;
    }
    async function Jc() {
      await g(async () => {
        const M = await ge("admin/workflows", {
          method: "POST",
          body: JSON.stringify({ name: t("Новый процесс") })
        });
        await Rn(), await Yt(M.id);
      });
    }
    async function Qc() {
      await g(async () => {
        l.value || await It(), r.value = null, s.value = null, l.value = null, Gt(), await Rn();
      });
    }
    function ed(M) {
      if (l.value) return;
      ut();
      const m = {
        id: crypto.randomUUID(),
        type: M.id,
        typeVersion: M.version || 1,
        name: M.name,
        position: [
          250 + s.value.nodes.length % 4 * 240,
          180 + Math.floor(s.value.nodes.length / 4) * 170
        ],
        parameters: {}
      };
      s.value.nodes.push(m), a.value = m.id, ct();
    }
    function td(M) {
      if (l.value) return;
      ut();
      const m = (s.value.connections[M.source] ??= { main: [] }).main, w = Number(M.sourceHandle || 0);
      for (; m.length <= w; ) m.push([]);
      m[w].some((K) => K.node === M.target) || m[w].push({ node: M.target, type: "main", index: 0 }), ct();
    }
    function nd({ edge: M }) {
      if (!l.value) {
        ut();
        for (const m of Object.values(s.value.connections))
          m.main = m.main.map(
            (w) => w.filter(
              (K) => !(M.source === Object.keys(s.value.connections).find(
                (be) => s.value.connections[be] === m
              ) && K.node === M.target && String(m.main.indexOf(w)) === M.sourceHandle)
            )
          );
        ct();
      }
    }
    function Fs() {
      if (l.value || !f.value) return;
      ut();
      const M = a.value;
      s.value.nodes = s.value.nodes.filter((m) => m.id !== M), delete s.value.connections[M];
      for (const m of Object.values(s.value.connections))
        m.main = m.main.map((w) => w.filter((K) => K.node !== M));
      a.value = "", ct();
    }
    function od() {
      if (l.value || !f.value) return;
      ut();
      const M = _n(f.value);
      M.id = crypto.randomUUID(), M.name += t(" · копия"), M.position = [M.position[0] + 40, M.position[1] + 120], s.value.nodes.push(M), a.value = M.id, ct();
    }
    function id({ node: M }) {
      if (l.value) return;
      ut();
      const m = s.value.nodes.find((w) => w.id === M.id);
      m.position = [M.position.x, M.position.y], ct();
    }
    function rd({ node: M }) {
      a.value = M.id, Y.value = null, N.value = Ge(f.value?.parameters || {}), Gt();
    }
    function sd() {
      g(() => {
        const M = JSON.parse(N.value);
        if (!M || Array.isArray(M) || typeof M != "object")
          throw Error(t("Ожидается объект JSON"));
        ut(), f.value.parameters = M, ct();
      });
    }
    async function Us() {
      Z.value = !0, await g(async () => {
        const M = await ge(
          `admin/workflow-inputs?${new URLSearchParams({ q: v.value, type: y.value })}`
        );
        k.value = M.items;
      }), Z.value = !1;
    }
    Me([v, y], () => {
      clearTimeout(ie), ie = setTimeout(Us, 250);
    });
    async function ld() {
      C.value = !0, I.value = null, $.value = Ze.value[0]?.id || "", await Us();
    }
    async function ad() {
      I.value && (c.value = !0, await g(async () => {
        l.value || await It();
        const M = await ge(
          `admin/workflows/${r.value.id}/simulate`,
          {
            method: "POST",
            body: JSON.stringify({
              graph: s.value,
              start_node: $.value,
              object_type: I.value.object_type,
              object_id: I.value.id,
              request_id: crypto.randomUUID()
            })
          }
        );
        C.value = !1, l.value = await ge(`admin/workflow-runs/${M.id}`), s.value = _n(l.value.graph), S.value = "history", Gt();
      }), c.value = !1);
    }
    async function qo() {
      if (!l.value) return;
      const M = l.value.id;
      try {
        const m = await ge(`admin/workflow-runs/${M}`);
        l.value?.id === M && (l.value = m);
      } catch (m) {
        u.value = m.message;
      }
    }
    async function Gs(M) {
      await g(async () => {
        await ge(`admin/workflow-runs/${l.value.id}/${M}`, {
          method: "POST",
          body: "{}"
        }), await qo();
      });
    }
    async function ud() {
      T.value = Ge({
        date: null,
        source: { id: "application", kind: "manual" },
        sender: null,
        participants: [],
        title: "Проверка шага",
        original: {},
        context: {}
      }), ce.value = !0;
    }
    async function cd() {
      await g(async () => {
        await It();
        const M = await ge(
          `admin/workflows/${r.value.id}/steps/${a.value}/simulate`,
          {
            method: "POST",
            body: JSON.stringify({ input: JSON.parse(T.value) })
          }
        );
        ce.value = !1, await Yt(r.value.id, M.id, { inspector: "history" });
      });
    }
    async function Ys(M) {
      await g(async () => {
        await ge(`admin/workflow-steps/${Ne.value.id}/resolve`, {
          method: "POST",
          body: JSON.stringify({
            resolution: M,
            ...M === "performed" ? { output: JSON.parse(D.value) } : {}
          })
        }), await qo();
      });
    }
    async function dd() {
      await g(async () => {
        await ge(`admin/workflow-runs/${l.value.id}/discard-sandbox`, {
          method: "POST",
          body: JSON.stringify({ include_children: !0 })
        }), await qo();
      });
    }
    async function fd() {
      await g(async () => {
        const M = r.value.id;
        await Yt(M), Gt();
      });
    }
    function hr(M) {
      if (l.value) return;
      const m = M === "undo" ? Se : ae, w = M === "undo" ? ae : Se;
      m.length && (w.push(JSON.stringify(s.value)), re = !0, s.value = JSON.parse(m.pop()), re = !1, ct());
    }
    function Ws(M) {
      !document.getElementById("workflows")?.classList.contains("active") || M.target.closest("input,textarea,select,[contenteditable]") || ((M.metaKey || M.ctrlKey) && M.key.toLowerCase() === "z" ? (M.preventDefault(), hr(M.shiftKey ? "redo" : "undo")) : (M.key === "Delete" || M.key === "Backspace") && Fs());
    }
    async function hd() {
      await g(async () => {
        await It();
        const M = await ge(`admin/workflows/${r.value.id}/export`), m = new Blob([Ge(M)], { type: "application/json" }), w = URL.createObjectURL(m), K = document.createElement("a");
        K.href = w, K.download = "workflow.improver.json", K.click(), URL.revokeObjectURL(w);
      });
    }
    async function pr() {
      await g(async () => {
        W.value = await ge("admin/workflow-imports/check", {
          method: "POST",
          body: JSON.stringify({
            package: J.value,
            mapping: P.value
          })
        }), P.value = W.value.mapping;
      });
    }
    async function pd(M) {
      await g(async () => {
        const m = M.target.files[0];
        if (m) {
          if (m.size > 2 * 1024 * 1024) throw Error(t("Слишком большой файл"));
          J.value = JSON.parse(await m.text()), P.value = { plugins: {}, bindings: {} }, W.value = null, await pr();
        }
      }), M.target.value = "";
    }
    async function gd() {
      await g(async () => {
        c.value = !0;
        const M = await ge("admin/workflow-imports", {
          method: "POST",
          body: JSON.stringify({
            package: J.value,
            mapping: P.value
          })
        });
        J.value = null, W.value = null, await Rn(), await Yt(M.id);
      }), c.value = !1;
    }
    return Me(S, Gt), Me(Ne, () => {
      D.value = Ge(Ne.value?.input || {});
    }), Me(a, () => {
      N.value = Ge(f.value?.parameters || {}), Gt();
    }), Ft(async () => {
      await g(async () => {
        await Rn();
        const M = await ge("admin/workflow-session");
        ke = !0, M.definition_id && M.run_id ? (await Yt(M.definition_id, M.run_id, M.view || {}), (M.run_id || location.hash === "#workflows") && Bs()) : location.hash === "#workflows" && Bs();
      }), window.addEventListener("pagehide", Hs), ee = setInterval(qo, 1500), document.addEventListener("keydown", Ws), document.querySelector('[data-panel="workflows"]')?.addEventListener("click", () => {
        document.body.classList.add("workflow-settings"), r.value || Rn().catch((M) => u.value = M.message);
      });
    }), Qi(() => {
      window.removeEventListener("pagehide", Hs), clearInterval(ee), clearTimeout(ie), clearTimeout(le), clearTimeout(we), document.removeEventListener("keydown", Ws);
    }), (M, m) => (A(), z("div", {
      class: Je(["wf-app", { "wf-editing": r.value }])
    }, [
      E("input", {
        ref_key: "importInput",
        ref: oe,
        class: "wf-file-input",
        type: "file",
        accept: ".json,application/json",
        "aria-label": "Выбрать файл процесса",
        onChange: pd
      }, null, 544),
      u.value ? (A(), z("div", K_, [
        Ae(te(u.value), 1),
        E("button", {
          onClick: m[0] || (m[0] = (w) => u.value = ""),
          "aria-label": "Закрыть"
        }, "×")
      ])) : fe("", !0),
      r.value ? (A(), z(pe, { key: 2 }, [
        E("header", ew, [
          E("button", { onClick: Qc }, "← Список"),
          qe(E("input", {
            "onUpdate:modelValue": m[2] || (m[2] = (w) => r.value.name = w),
            disabled: !!l.value,
            "aria-label": "Название процесса",
            onChange: ct
          }, null, 40, tw), [
            [Pt, r.value.name]
          ]),
          l.value ? fe("", !0) : (A(), z("label", nw, [
            qe(E("input", {
              type: "checkbox",
              "onUpdate:modelValue": m[3] || (m[3] = (w) => r.value.enabled = w),
              disabled: r.value.fallback,
              onChange: ct
            }, null, 40, ow), [
              [Tl, r.value.enabled]
            ]),
            m[44] || (m[44] = Ae("Включён", -1))
          ])),
          E("small", null, te(d.value), 1),
          r.value.runs?.length ? qe((A(), z("select", {
            key: 1,
            "onUpdate:modelValue": m[4] || (m[4] = (w) => G.value = w),
            "aria-label": "История запусков",
            onChange: m[5] || (m[5] = (w) => G.value && Yt(r.value.id, G.value, { inspector: "history" }))
          }, [
            m[45] || (m[45] = E("option", { value: "" }, "История запусков", -1)),
            (A(!0), z(pe, null, Ve(r.value.runs, (w) => (A(), z("option", {
              key: w.id,
              value: w.id
            }, te(w.mode === "simulation" ? "Симуляция" : "Рабочий") + " · " + te(me(w.state)) + " · " + te(new Date(w.created_at).toLocaleString()), 9, iw))), 128))
          ], 544)), [
            [Sn, G.value]
          ]) : fe("", !0),
          l.value ? fe("", !0) : (A(), z(pe, { key: 2 }, [
            E("button", {
              onClick: m[6] || (m[6] = (w) => It()),
              disabled: c.value
            }, "Сохранить", 8, rw),
            E("button", {
              onClick: qc,
              disabled: c.value
            }, " Опубликовать ", 8, sw)
          ], 64)),
          E("button", {
            class: "primary",
            onClick: ld,
            disabled: c.value
          }, te(l.value ? "Новая симуляция" : "Симуляция"), 9, lw),
          !l.value && !r.value.builtin && !r.value.owner_plugin_id && !r.value.deleted_at ? (A(), z("button", {
            key: 3,
            onClick: m[7] || (m[7] = (w) => X.value = !0),
            disabled: c.value
          }, " Удалить процесс", 8, aw)) : fe("", !0),
          l.value ? (A(), z("button", {
            key: 4,
            onClick: fd
          }, "Выйти из отладки")) : fe("", !0)
        ]),
        X.value ? (A(), z("div", uw, [
          E("p", null, " Удалить процесс «" + te(r.value.name) + "»? Новые объекты больше не будут запускать этот процесс. История сохранится. ", 1),
          E("button", {
            onClick: Zc,
            disabled: c.value
          }, "Удалить", 8, cw),
          E("button", {
            onClick: m[8] || (m[8] = (w) => X.value = !1),
            disabled: c.value
          }, "Отмена", 8, dw)
        ])) : fe("", !0),
        !l.value && r.value.pending_update ? (A(), z("details", fw, [
          E("summary", null, " Обновление процесса · " + te(r.value.pending_update.version), 1),
          m[50] || (m[50] = E("p", null, " Выберите версию для конфликтующих изменений. Рабочий процесс остаётся прежним до применения слияния; неопубликованные правки сохраняются в черновике. ", -1)),
          (A(!0), z(pe, null, Ve(r.value.pending_update.conflicts, (w) => (A(), z("div", {
            key: w.path,
            class: "wf-merge-conflict"
          }, [
            E("strong", null, te(Xc(w)), 1),
            w.reason.startsWith("invalid_graph:") ? (A(), z("p", hw, " Выбранные изменения нарушают структуру графа. Выберите свою версию графа целиком или граф из обновления. Остальные настройки процесса сохраняются. ")) : fe("", !0),
            E("div", pw, [
              E("div", null, [
                m[46] || (m[46] = Ae(" Исходная версия ", -1)),
                E("pre", null, te(Ge(w.base)), 1)
              ]),
              E("div", null, [
                m[47] || (m[47] = Ae(" Ваши изменения ", -1)),
                E("pre", null, te(Ge(w.local)), 1)
              ]),
              E("div", null, [
                m[48] || (m[48] = Ae(" Обновление ", -1)),
                E("pre", null, te(Ge(w.incoming)), 1)
              ])
            ]),
            qe(E("select", {
              "onUpdate:modelValue": (K) => q.value[w.path] = K,
              disabled: c.value,
              onChange: Kc,
              "aria-label": w.path
            }, [...m[49] || (m[49] = [
              E("option", { value: void 0 }, "Выберите версию", -1),
              E("option", { value: "local" }, "Оставить свои изменения", -1),
              E("option", { value: "incoming" }, "Принять обновление", -1)
            ])], 40, gw), [
              [Sn, q.value[w.path]]
            ])
          ]))), 128)),
          E("button", {
            onClick: Wc,
            disabled: c.value
          }, " Обновить сравнение ", 8, vw),
          r.value.pending_update.unresolved ? (A(), z("p", mw, " Осталось выбрать: " + te(r.value.pending_update.unresolved), 1)) : fe("", !0),
          E("button", {
            onClick: jc,
            disabled: c.value || r.value.pending_update.unresolved > 0
          }, " Применить слияние ", 8, yw)
        ])) : fe("", !0),
        l.value ? (A(), z("div", _w, [
          E("strong", null, te(l.value.mode === "simulation" ? "Симуляция" : "Рабочий запуск") + " · " + te(me(l.value.state)), 1),
          l.value.mode === "simulation" ? (A(), z("span", ww, "Рабочие объекты и очереди отправки изолированы от этого запуска.")) : fe("", !0),
          m[51] || (m[51] = E("a", { href: "/app/#tab=review" }, "Открыть Review ↗", -1)),
          l.value.state === "FAILED" ? (A(), z("button", {
            key: 1,
            onClick: m[9] || (m[9] = (w) => Gs("resume"))
          }, " Продолжить с ошибочного шага")) : fe("", !0),
          ["COMPLETED", "CANCELLED", "REJECTED"].includes(l.value.state) ? fe("", !0) : (A(), z("button", {
            key: 2,
            onClick: m[10] || (m[10] = (w) => Gs("cancel"))
          }, " Остановить "))
        ])) : fe("", !0),
        l.value?.mode === "simulation" ? (A(), z("div", bw, [
          E("button", { onClick: dd }, " Остановить симуляцию и удалить тестовые данные"),
          m[52] || (m[52] = E("small", null, "История и снимки шагов сохраняются.", -1))
        ])) : fe("", !0),
        E("div", xw, [
          l.value ? fe("", !0) : (A(), z("aside", Sw, [
            m[54] || (m[54] = E("h3", null, "Компоненты", -1)),
            qe(E("input", {
              "onUpdate:modelValue": m[11] || (m[11] = (w) => V.value = w),
              type: "search",
              placeholder: "Поиск шага"
            }, null, 512), [
              [Pt, V.value]
            ]),
            (A(!0), z(pe, null, Ve(x.value, (w) => (A(), z("button", {
              key: w.id,
              onClick: (K) => ed(w)
            }, [
              E("img", {
                src: w.icon,
                alt: ""
              }, null, 8, Cw),
              E("span", Nw, [
                Ae(te(w.name), 1),
                w.source_label ? (A(), z("small", kw, "Источник: " + te(w.source_label), 1)) : fe("", !0)
              ]),
              m[53] || (m[53] = E("span", null, "＋", -1))
            ], 8, Ew))), 128)),
            E("div", Tw, [
              E("button", { onClick: hd }, "Экспорт"),
              E("button", {
                onClick: m[12] || (m[12] = (w) => oe.value.click())
              }, "Импорт"),
              E("button", {
                onClick: m[13] || (m[13] = (w) => hr("undo"))
              }, "↶"),
              E("button", {
                onClick: m[14] || (m[14] = (w) => hr("redo"))
              }, "↷")
            ])
          ])),
          E("div", Mw, [
            Ie(se(j0), {
              nodes: Zo.value,
              edges: at.value,
              "min-zoom": 0.15,
              "max-zoom": 2,
              "nodes-connectable": !l.value,
              "delete-key-code": null,
              "fit-view-on-init": "",
              onConnect: td,
              onNodeClick: rd,
              onNodeDragStop: id,
              onEdgeDoubleClick: nd,
              onMoveEnd: Gt
            }, {
              "node-workflow": _t((w) => [
                Ie(H_, js(Ur(w)), null, 16)
              ]),
              "edge-workflow": _t((w) => [
                Ie(X_, js(Ur(w)), null, 16)
              ]),
              default: _t(() => [
                Ie(se(i_), {
                  "pattern-color": "#adb7c5",
                  gap: 20
                }),
                Ie(se(O_), { "show-interactive": !1 }),
                Ie(F_, { id: "workflow-arrow" })
              ]),
              _: 1
            }, 8, ["nodes", "edges", "nodes-connectable"])
          ]),
          E("aside", Iw, [
            E("nav", null, [
              E("button", {
                onClick: m[15] || (m[15] = (w) => S.value = "parameters"),
                class: Je({ active: S.value === "parameters" })
              }, te(l.value ? "Данные шага" : "Свойства"), 3),
              l.value ? (A(), z("button", {
                key: 0,
                onClick: m[16] || (m[16] = (w) => S.value = "history"),
                class: Je({ active: S.value === "history" })
              }, " История", 2)) : fe("", !0),
              l.value ? (A(), z("button", {
                key: 1,
                onClick: m[17] || (m[17] = (w) => S.value = "context"),
                class: Je({ active: S.value === "context" })
              }, " Контекст ", 2)) : fe("", !0)
            ]),
            S.value === "parameters" ? (A(), z(pe, { key: 0 }, [
              f.value ? (A(), z(pe, { key: 0 }, [
                E("h3", null, [
                  E("img", {
                    src: p.value[f.value.type]?.icon,
                    alt: ""
                  }, null, 8, $w),
                  Ae(te(f.value.name), 1)
                ]),
                p.value[f.value.type]?.source_label ? (A(), z("p", Pw, " Источник: " + te(p.value[f.value.type].source_label), 1)) : fe("", !0),
                Ne.value ? (A(), z("p", {
                  key: 1,
                  class: Je({ "wf-error": Ne.value.error })
                }, te(me(Ne.value.state)) + " · попыток: " + te(Ne.value.attempts) + " " + te(Ne.value.error), 3)) : fe("", !0),
                l.value ? (A(), z(pe, { key: 3 }, [
                  Ne.value?.state === "WAITING_EFFECT" ? (A(), z("section", db, [
                    m[81] || (m[81] = E("h3", null, "Проверьте результат во внешней системе", -1)),
                    m[82] || (m[82] = E("p", null, " Повтор возможен после подтверждения, что действие не было выполнено. ", -1)),
                    E("button", {
                      onClick: m[28] || (m[28] = (w) => Ys("not_performed"))
                    }, " Действие не выполнено — повторить"),
                    E("label", null, [
                      m[80] || (m[80] = Ae("Подтверждённый выходной конверт", -1)),
                      qe(E("textarea", {
                        "onUpdate:modelValue": m[29] || (m[29] = (w) => D.value = w)
                      }, null, 512), [
                        [Pt, D.value]
                      ])
                    ]),
                    E("button", {
                      onClick: m[30] || (m[30] = (w) => Ys("performed"))
                    }, " Действие выполнено — сохранить результат ")
                  ])) : fe("", !0),
                  E("details", fb, [
                    m[83] || (m[83] = E("summary", null, "Вход", -1)),
                    E("pre", null, te(Ge(vt.value.input)), 1)
                  ]),
                  E("details", hb, [
                    m[84] || (m[84] = E("summary", null, "Выход", -1)),
                    E("pre", null, te(Ge(vt.value.output)), 1)
                  ]),
                  E("details", pb, [
                    m[85] || (m[85] = E("summary", null, "Изменения", -1)),
                    (A(!0), z(pe, null, Ve(vt.value.changes, (w, K) => (A(), z("div", {
                      key: K,
                      class: "wf-change"
                    }, [
                      E("code", null, te(w.path), 1),
                      E("del", null, [
                        E("pre", null, te(Ge(w.before)), 1)
                      ]),
                      E("ins", null, [
                        E("pre", null, te(Ge(w.after)), 1)
                      ])
                    ]))), 128))
                  ])
                ], 64)) : (A(), z(pe, { key: 2 }, [
                  E("label", null, [
                    m[55] || (m[55] = Ae("Название", -1)),
                    qe(E("input", {
                      "onUpdate:modelValue": m[18] || (m[18] = (w) => f.value.name = w),
                      onChange: ct
                    }, null, 544), [
                      [Pt, f.value.name]
                    ])
                  ]),
                  E("p", Aw, te(f.value.id), 1),
                  f.value.type === "core.set" ? (A(), z("p", Dw, " values: поля context.* и значения. Ссылка на входное поле: =context.имя ")) : fe("", !0),
                  f.value.type === "core.condition" ? (A(), z("p", Ow, " path, operator (equals, contains, exists, greater), value ")) : fe("", !0),
                  f.value.type === "core.trigger" ? (A(), z("p", Rw, te(f.value.parameters.action ? "Процесс запускается кнопкой в карточке подходящего объекта." : "При появлении объекта выбранного типа связанные процессы запускаются параллельно."), 1)) : fe("", !0),
                  f.value.type === "core.review" ? (A(), z("p", Vw, " title и description: запрос пользователю ")) : fe("", !0),
                  f.value.type === "core.optional" ? (A(), z(pe, { key: 4 }, [
                    E("label", null, [
                      m[57] || (m[57] = Ae("Установленный компонент", -1)),
                      E("select", {
                        onChange: m[19] || (m[19] = (w) => b(w.target.value))
                      }, [
                        m[56] || (m[56] = E("option", { value: "" }, " Выберите компонент или задайте ID ниже ", -1)),
                        (A(!0), z(pe, null, Ve(i.value, (w, K) => (A(), z("option", {
                          key: K,
                          value: K
                        }, te(w.name) + " · " + te(w.package_id) + " / " + te(w.component_id), 9, Bw))), 128))
                      ], 32)
                    ]),
                    m[58] || (m[58] = E("p", { class: "wf-hint" }, " Если плагин или компонент недоступен, используется выход «Пропущено», а без его подключения — «Далее». Ошибки доступного компонента обрабатываются обычным способом. ", -1))
                  ], 64)) : fe("", !0),
                  (A(!0), z(pe, null, Ve(_.value, ([w, K]) => (A(), z("div", { key: w }, [
                    E("label", null, [
                      Ae(te(K.title || w), 1),
                      f.value.type === "core.confluence.publish" && w === "plugin_id" ? (A(), z("select", {
                        key: 0,
                        "aria-label": "Источник Confluence",
                        value: f.value.parameters[w] || "",
                        onChange: (be) => Ce(w, K, be.target.value)
                      }, [
                        E("option", Hw, te(h.value.length ? "Выберите источник" : "Нет источников Confluence"), 1),
                        f.value.parameters[w] && !h.value.some(
                          (be) => be.plugin_id === f.value.parameters[w]
                        ) ? (A(), z("option", {
                          key: 0,
                          value: f.value.parameters[w],
                          disabled: ""
                        }, " Источник недоступен ", 8, Lw)) : fe("", !0),
                        (A(!0), z(pe, null, Ve(h.value, (be) => (A(), z("option", {
                          key: be.plugin_id,
                          value: be.plugin_id
                        }, te(be.source_label), 9, Fw))), 128))
                      ], 40, zw)) : K.enum ? (A(), z("select", {
                        key: 1,
                        "aria-label": K.title || w,
                        value: f.value.parameters[w],
                        onChange: (be) => Ce(w, K, be.target.value)
                      }, [
                        m[59] || (m[59] = E("option", { value: "" }, "Не задано", -1)),
                        (A(!0), z(pe, null, Ve(K.enum, (be) => (A(), z("option", {
                          key: be,
                          value: be
                        }, te(K.enumNames?.[be] || be), 9, Gw))), 128))
                      ], 40, Uw)) : K.type === "boolean" ? (A(), z("input", {
                        key: 2,
                        type: "checkbox",
                        checked: f.value.parameters[w],
                        onChange: (be) => Ce(w, K, be.target.checked)
                      }, null, 40, Yw)) : K.format === "textarea" ? (A(), z("textarea", {
                        key: 3,
                        value: xe(w, K),
                        onChange: (be) => Ce(w, K, be.target.value)
                      }, null, 40, Ww)) : ["string", "number", "integer"].includes(K.type) ? (A(), z("input", {
                        key: 4,
                        type: K.type === "string" ? "text" : "number",
                        value: xe(w, K),
                        onChange: (be) => Ce(w, K, be.target.value)
                      }, null, 40, Xw)) : (A(), z("textarea", {
                        key: 5,
                        value: xe(w, K),
                        spellcheck: "false",
                        onChange: (be) => Ce(w, K, be.target.value)
                      }, null, 40, Kw))
                    ])
                  ]))), 128)),
                  f.value.type === "core.trigger" ? (A(), z("section", jw, [
                    E("label", null, [
                      E("input", {
                        type: "checkbox",
                        checked: !!f.value.parameters.action,
                        onChange: m[20] || (m[20] = (w) => R(w.target.checked))
                      }, null, 40, Zw),
                      m[60] || (m[60] = Ae("Кнопка действия на объекте", -1))
                    ]),
                    f.value.parameters.action ? (A(), z(pe, { key: 0 }, [
                      E("label", null, [
                        m[61] || (m[61] = Ae("Код действия", -1)),
                        qe(E("input", {
                          "aria-label": "Код действия",
                          "onUpdate:modelValue": m[21] || (m[21] = (w) => f.value.parameters.action.id = w),
                          onChange: O
                        }, null, 544), [
                          [Pt, f.value.parameters.action.id]
                        ])
                      ]),
                      E("label", null, [
                        m[62] || (m[62] = Ae("Текст кнопки", -1)),
                        qe(E("input", {
                          "aria-label": "Текст кнопки",
                          "onUpdate:modelValue": m[22] || (m[22] = (w) => f.value.parameters.action.label = w),
                          onChange: O
                        }, null, 544), [
                          [Pt, f.value.parameters.action.label]
                        ])
                      ]),
                      m[69] || (m[69] = E("h4", null, "Условия показа кнопки", -1)),
                      m[70] || (m[70] = E("p", { class: "wf-hint" }, " Все условия должны выполниться. Они повторно проверяются при нажатии. Без условий кнопка доступна для всех объектов выбранного типа. ", -1)),
                      m[71] || (m[71] = E("p", { class: "wf-hint" }, " Поля: title — тема, creator — создатель, original.status — статус, original.* — другие данные объекта. Для создателя выберите «Это я». ", -1)),
                      (A(!0), z(pe, null, Ve(f.value.parameters.action.checks || [], (w, K) => (A(), z("div", {
                        key: K,
                        class: "wf-action-check"
                      }, [
                        E("label", null, [
                          m[63] || (m[63] = Ae("Поле", -1)),
                          qe(E("input", {
                            "aria-label": "Поле условия",
                            "onUpdate:modelValue": (be) => w.path = be,
                            onChange: O,
                            list: "workflow-action-fields"
                          }, null, 40, qw), [
                            [Pt, w.path]
                          ])
                        ]),
                        E("label", null, [
                          m[64] || (m[64] = Ae("Проверка", -1)),
                          qe(E("select", {
                            "aria-label": "Проверка условия",
                            "onUpdate:modelValue": (be) => w.operator = be,
                            onChange: O
                          }, [
                            (A(), z(pe, null, Ve(B, ([be, wn]) => E("option", {
                              key: be,
                              value: be
                            }, te(wn), 9, Qw)), 64))
                          ], 40, Jw), [
                            [Sn, w.operator]
                          ])
                        ]),
                        [
                          "exists",
                          "not_exists",
                          "is_me",
                          "in",
                          "not_in"
                        ].includes(w.operator) ? fe("", !0) : (A(), z("label", eb, [
                          m[66] || (m[66] = Ae("Тип значения", -1)),
                          E("select", {
                            "aria-label": "Тип значения условия",
                            value: typeof w.value,
                            onChange: (be) => ne(w, be.target.value)
                          }, [...m[65] || (m[65] = [
                            E("option", { value: "string" }, "Текст", -1),
                            E("option", { value: "number" }, "Число", -1),
                            E("option", { value: "boolean" }, " Да / нет (true / false) ", -1),
                            E("option", { value: "object" }, "JSON", -1)
                          ])], 40, tb)
                        ])),
                        ["exists", "not_exists", "is_me"].includes(
                          w.operator
                        ) ? fe("", !0) : (A(), z("label", nb, [
                          m[67] || (m[67] = Ae("Значение", -1)),
                          E("input", {
                            "aria-label": "Значение условия",
                            value: ["in", "not_in"].includes(w.operator) || typeof w.value == "object" ? Ge(w.value) : w.value,
                            onChange: (be) => j(w, be.target.value)
                          }, null, 40, ob)
                        ])),
                        ["exists", "not_exists", "is_me"].includes(
                          w.operator
                        ) ? fe("", !0) : (A(), z("label", ib, [
                          qe(E("input", {
                            type: "checkbox",
                            "onUpdate:modelValue": (be) => w.ignore_case = be,
                            onChange: O
                          }, null, 40, rb), [
                            [Tl, w.ignore_case]
                          ]),
                          m[68] || (m[68] = Ae("Без учёта регистра", -1))
                        ])),
                        E("button", {
                          onClick: (be) => H(K)
                        }, " Удалить условие ", 8, sb)
                      ]))), 128)),
                      m[72] || (m[72] = fl('<datalist id="workflow-action-fields"><option value="title"></option><option value="creator"></option><option value="original.status"></option><option value="original.priority"></option><option value="source.id"></option><option value="sender.address"></option></datalist>', 1)),
                      E("button", { onClick: U }, "Добавить условие")
                    ], 64)) : fe("", !0)
                  ])) : fe("", !0),
                  E("label", null, [
                    m[73] || (m[73] = Ae("Параметры JSON", -1)),
                    qe(E("textarea", {
                      "onUpdate:modelValue": m[23] || (m[23] = (w) => N.value = w),
                      spellcheck: "false"
                    }, null, 512), [
                      [Pt, N.value]
                    ])
                  ]),
                  E("button", { onClick: sd }, "Применить параметры"),
                  E("details", null, [
                    m[79] || (m[79] = E("summary", null, "Выполнение и ошибки", -1)),
                    E("label", null, [
                      m[74] || (m[74] = Ae("Число попыток", -1)),
                      E("input", {
                        type: "number",
                        min: "1",
                        max: "8",
                        value: f.value.settings?.max_attempts || f.value.parameters?.max_attempts || 3,
                        onChange: m[24] || (m[24] = (w) => Mt("max_attempts", Number(w.target.value)))
                      }, null, 40, lb)
                    ]),
                    E("label", null, [
                      m[76] || (m[76] = Ae("После ошибки", -1)),
                      E("select", {
                        value: f.value.settings?.on_error || f.value.parameters?.on_error || "stop",
                        onChange: m[25] || (m[25] = (w) => Mt("on_error", w.target.value))
                      }, [...m[75] || (m[75] = [
                        E("option", { value: "stop" }, "Остановить процесс", -1),
                        E("option", { value: "branch" }, "Перейти по ветке ошибки", -1),
                        E("option", { value: "continue" }, " Продолжить (необязательный шаг) ", -1)
                      ])], 40, ab)
                    ]),
                    E("label", null, [
                      E("input", {
                        type: "checkbox",
                        checked: f.value.settings?.optional,
                        onChange: m[26] || (m[26] = (w) => Mt("optional", w.target.checked))
                      }, null, 40, ub),
                      m[77] || (m[77] = Ae("Необязательный шаг", -1))
                    ]),
                    E("label", null, [
                      E("input", {
                        type: "checkbox",
                        checked: f.value.settings?.require_review,
                        onChange: m[27] || (m[27] = (w) => Mt("require_review", w.target.checked))
                      }, null, 40, cb),
                      m[78] || (m[78] = Ae("Подтверждение внешнего действия", -1))
                    ])
                  ]),
                  E("button", { onClick: ud }, "Проверить этот шаг"),
                  E("div", { class: "wf-node-actions" }, [
                    E("button", { onClick: od }, "Дублировать"),
                    E("button", { onClick: Fs }, "Удалить шаг")
                  ])
                ], 64))
              ], 64)) : (A(), z("p", gb, "Выберите шаг на схеме"))
            ], 64)) : S.value === "history" ? (A(), z(pe, { key: 1 }, [
              m[86] || (m[86] = E("h3", null, "История движения", -1)),
              (A(!0), z(pe, null, Ve(l.value.history, (w, K) => (A(), z("button", {
                key: w.id,
                class: Je(["wf-history-item", { active: Y.value === K }]),
                onClick: (be) => {
                  Y.value = K, a.value = w.node_id, S.value = "parameters";
                }
              }, [
                E("time", null, te(new Date(w.created_at).toLocaleTimeString()), 1),
                E("strong", null, te(s.value.nodes.find((be) => be.id === w.node_id)?.name || w.kind), 1),
                E("span", null, te(w.kind === "transition" ? `${gt(w.data.from)} → ${gt(w.data.to)}` : me(w.kind.toUpperCase())), 1),
                w.data.changes?.length ? (A(), z("small", mb, "Изменений: " + te(w.data.changes.length), 1)) : fe("", !0)
              ], 10, vb))), 128)),
              l.value.children.length ? (A(), z("h3", yb, "Дочерние процессы")) : fe("", !0),
              (A(!0), z(pe, null, Ve(l.value.children, (w) => (A(), z("button", {
                key: w.id,
                onClick: (K) => Yt(w.definition_id, w.id)
              }, te(w.object_type) + " · " + te(me(w.state)), 9, _b))), 128))
            ], 64)) : (A(), z(pe, { key: 2 }, [
              m[87] || (m[87] = E("h3", null, "Текущий контекст", -1)),
              E("pre", null, te(Ge(l.value.output.context)), 1),
              m[88] || (m[88] = E("h3", null, "История изменений контекста", -1)),
              (A(!0), z(pe, null, Ve(l.value.history, (w) => (A(), z(pe, {
                key: w.id
              }, [
                w.data.changes?.some((K) => K.path.startsWith("/context")) ? (A(), z("div", wb, [
                  E("strong", null, te(gt(w.node_id)) + " · " + te(new Date(w.created_at).toLocaleTimeString()), 1),
                  (A(!0), z(pe, null, Ve(w.data.changes.filter(
                    (K) => K.path.startsWith("/context")
                  ), (K, be) => (A(), z("div", {
                    key: be,
                    class: "wf-change"
                  }, [
                    E("code", null, te(K.path), 1),
                    E("del", null, [
                      E("pre", null, te(Ge(K.before)), 1)
                    ]),
                    E("ins", null, [
                      E("pre", null, te(Ge(K.after)), 1)
                    ])
                  ]))), 128))
                ])) : fe("", !0)
              ], 64))), 128))
            ], 64))
          ])
        ])
      ], 64)) : (A(), z(pe, { key: 1 }, [
        E("header", j_, [
          m[42] || (m[42] = E("div", null, [
            E("h2", null, "Процессы"),
            E("p", null, "Процессы обработки событий и действий на объектах")
          ], -1)),
          E("div", Z_, [
            E("button", {
              onClick: m[1] || (m[1] = (w) => oe.value.click())
            }, "Импортировать процесс"),
            E("button", {
              class: "primary",
              onClick: Jc
            }, "Создать процесс")
          ])
        ]),
        E("div", q_, [
          (A(!0), z(pe, null, Ve(n.value, (w) => (A(), z("button", {
            key: w.id,
            class: "wf-list-item",
            onClick: (K) => Yt(w.id)
          }, [
            E("span", null, [
              E("strong", null, te(w.name), 1),
              E("small", null, te(w.description), 1)
            ]),
            E("span", null, [
              Ae(te(w.enabled ? "Включён" : "Отключён") + " · " + te(w.published_version ? `Версия ${w.published_version}` : "Черновик"), 1),
              E("small", null, te(w.active_runs) + " активных запусков", 1),
              w.pending_update ? (A(), z("small", Q_, "Обновление требует слияния")) : fe("", !0)
            ]),
            m[43] || (m[43] = E("span", null, "→", -1))
          ], 8, J_))), 128))
        ])
      ], 64)),
      J.value ? (A(), z("div", bb, [
        E("section", xb, [
          E("header", null, [
            m[89] || (m[89] = E("h2", null, "Импорт процесса", -1)),
            E("button", {
              onClick: m[31] || (m[31] = (w) => {
                J.value = null, W.value = null;
              })
            }, " × ")
          ]),
          m[92] || (m[92] = E("p", null, " Импорт создаст новый отключённый черновик. Проверьте код JavaScript и выберите локальные источники. ", -1)),
          W.value ? (A(), z(pe, { key: 0 }, [
            (A(!0), z(pe, null, Ve(W.value.issues, (w) => (A(), z("p", {
              key: w,
              class: "wf-error"
            }, te(w), 1))), 128)),
            (A(!0), z(pe, null, Ve(W.value.optional_components || [], (w) => (A(), z("p", {
              key: w.node_id,
              class: "wf-hint"
            }, " Опционально: " + te(w.package_id) + " / " + te(w.component_id) + " — " + te(w.available ? "доступен" : "будет пропущен") + " " + te(w.error || ""), 1))), 128)),
            (A(!0), z(pe, null, Ve(W.value.plugins, (w) => (A(), z("label", {
              key: w.dependency.id
            }, [
              Ae(te(w.dependency.package_id) + " / " + te(w.dependency.component_id) + " · версия " + te(w.dependency.component_version), 1),
              qe(E("select", {
                "onUpdate:modelValue": (K) => P.value.plugins[w.dependency.id] = K,
                onChange: pr
              }, [
                m[90] || (m[90] = E("option", { value: "" }, "Выберите установленный компонент", -1)),
                (A(!0), z(pe, null, Ve(w.candidates, (K) => (A(), z("option", {
                  key: K.id,
                  value: K.id
                }, te(K.label), 9, Eb))), 128))
              ], 40, Sb), [
                [Sn, P.value.plugins[w.dependency.id]]
              ])
            ]))), 128)),
            (A(!0), z(pe, null, Ve(W.value.bindings, (w) => (A(), z("label", {
              key: w.binding.id
            }, [
              Ae(te(w.binding.id) + " · " + te(w.binding.source_type || w.binding.package_id), 1),
              qe(E("select", {
                "onUpdate:modelValue": (K) => P.value.bindings[w.binding.id] = K,
                onChange: pr
              }, [
                m[91] || (m[91] = E("option", { value: "" }, "Выберите локальный источник", -1)),
                (A(!0), z(pe, null, Ve(w.candidates, (K) => (A(), z("option", {
                  key: K.id,
                  value: K.id
                }, te(K.label), 9, Nb))), 128))
              ], 40, Cb), [
                [Sn, P.value.bindings[w.binding.id]]
              ])
            ]))), 128)),
            W.value.ready ? (A(), z("p", kb, " Проверка пройдена. Секреты, история и активные запуски не переносятся. ")) : fe("", !0)
          ], 64)) : fe("", !0),
          E("footer", null, [
            E("button", {
              onClick: m[32] || (m[32] = (w) => {
                J.value = null, W.value = null;
              })
            }, " Отмена"),
            E("button", {
              class: "primary",
              disabled: !W.value?.ready || c.value,
              onClick: gd
            }, " Импортировать черновик ", 8, Tb)
          ])
        ])
      ])) : fe("", !0),
      ce.value ? (A(), z("div", Mb, [
        E("section", Ib, [
          E("header", null, [
            m[93] || (m[93] = E("h2", null, "Проверка шага", -1)),
            E("button", {
              onClick: m[33] || (m[33] = (w) => ce.value = !1)
            }, "×")
          ]),
          m[94] || (m[94] = E("p", null, " Входной конверт JSON. Изменения выполняются в отдельной области симуляции. ", -1)),
          qe(E("textarea", {
            "onUpdate:modelValue": m[34] || (m[34] = (w) => T.value = w),
            spellcheck: "false",
            style: { "min-height": "350px" }
          }, null, 512), [
            [Pt, T.value]
          ]),
          E("footer", null, [
            E("button", {
              onClick: m[35] || (m[35] = (w) => ce.value = !1)
            }, "Отмена"),
            E("button", {
              class: "primary",
              onClick: cd
            }, "Проверить")
          ])
        ])
      ])) : fe("", !0),
      C.value ? (A(), z("div", {
        key: 5,
        class: "wf-modal-backdrop",
        onClick: m[41] || (m[41] = Dh((w) => C.value = !1, ["self"]))
      }, [
        E("section", $b, [
          E("header", null, [
            m[95] || (m[95] = E("h2", null, "Вход симуляции", -1)),
            E("button", {
              onClick: m[36] || (m[36] = (w) => C.value = !1)
            }, "×")
          ]),
          m[98] || (m[98] = E("p", null, " Выберите объект. Симуляция получит его снимок в отдельной области данных. ", -1)),
          E("label", null, [
            m[96] || (m[96] = Ae("Стартовый узел", -1)),
            qe(E("select", {
              "onUpdate:modelValue": m[37] || (m[37] = (w) => $.value = w)
            }, [
              (A(!0), z(pe, null, Ve(Ze.value, (w) => (A(), z("option", {
                key: w.id,
                value: w.id
              }, te(w.name), 9, Pb))), 128))
            ], 512), [
              [Sn, $.value]
            ])
          ]),
          E("div", Ab, [
            qe(E("select", {
              "onUpdate:modelValue": m[38] || (m[38] = (w) => y.value = w),
              "aria-label": "Вид объекта"
            }, [...m[97] || (m[97] = [
              fl('<option value="">Все объекты</option><option value="email">Письма</option><option value="message">Сообщения</option><option value="result">Результаты встреч</option><option value="merge_request">MR</option><option value="meeting">Встречи</option><option value="task">Задачи</option><option value="assignment">Поручения</option><option value="document">Документы</option><option value="thread">Переписки</option>', 10)
            ])], 512), [
              [Sn, y.value]
            ]),
            qe(E("input", {
              "onUpdate:modelValue": m[39] || (m[39] = (w) => v.value = w),
              type: "search",
              placeholder: "Найти по теме или названию",
              autofocus: ""
            }, null, 512), [
              [Pt, v.value]
            ])
          ]),
          Z.value ? (A(), z("p", Db, "Поиск…")) : fe("", !0),
          E("div", Ob, [
            (A(!0), z(pe, null, Ve(k.value, (w) => (A(), z("button", {
              key: `${w.object_type}:${w.id}`,
              class: Je({
                active: I.value?.id === w.id && I.value?.object_type === w.object_type
              }),
              onClick: (K) => I.value = w
            }, [
              E("strong", null, te(w.title || "Без темы"), 1),
              E("small", null, te(w.subtype) + " · " + te(new Date(w.date).toLocaleString()), 1)
            ], 10, Rb))), 128)),
            !k.value.length && !Z.value ? (A(), z("p", Vb, "Подходящих объектов нет")) : fe("", !0)
          ]),
          E("footer", null, [
            E("button", {
              onClick: m[40] || (m[40] = (w) => C.value = !1)
            }, "Отмена"),
            E("button", {
              class: "primary",
              disabled: !I.value || c.value,
              onClick: ad
            }, " Запустить симуляцию ", 8, Bb)
          ])
        ])
      ])) : fe("", !0)
    ], 2));
  }
}, Ea = document.getElementById("workflow-editor");
Ea && Vh(zb).mount(Ea);
