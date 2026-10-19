// @__NO_SIDE_EFFECTS__
function ss(e) {
  const t = /* @__PURE__ */ Object.create(null);
  for (const n of e.split(",")) t[n] = 1;
  return (n) => n in t;
}
const He = {}, Ln = [], Rt = () => {
}, Ea = () => !1, Ui = (e) => e.charCodeAt(0) === 111 && e.charCodeAt(1) === 110 && // uppercase letter
(e.charCodeAt(2) > 122 || e.charCodeAt(2) < 97), ls = (e) => e.startsWith("onUpdate:"), at = Object.assign, as = (e, t) => {
  const n = e.indexOf(t);
  n > -1 && e.splice(n, 1);
}, vd = Object.prototype.hasOwnProperty, De = (e, t) => vd.call(e, t), _e = Array.isArray, Fn = (e) => Fo(e) === "[object Map]", io = (e) => Fo(e) === "[object Set]", Ws = (e) => Fo(e) === "[object Date]", Ee = (e) => typeof e == "function", Ye = (e) => typeof e == "string", Nt = (e) => typeof e == "symbol", Be = (e) => e !== null && typeof e == "object", Ca = (e) => (Be(e) || Ee(e)) && Ee(e.then) && Ee(e.catch), Na = Object.prototype.toString, Fo = (e) => Na.call(e), md = (e) => Fo(e).slice(8, -1), ka = (e) => Fo(e) === "[object Object]", us = (e) => Ye(e) && e !== "NaN" && e[0] !== "-" && "" + parseInt(e, 10) === e, vo = /* @__PURE__ */ ss(
  // the leading comma is intentional so empty string "" is also included
  ",key,ref,ref_for,ref_key,onVnodeBeforeMount,onVnodeMounted,onVnodeBeforeUpdate,onVnodeUpdated,onVnodeBeforeUnmount,onVnodeUnmounted"
), Gi = (e) => {
  const t = /* @__PURE__ */ Object.create(null);
  return ((n) => t[n] || (t[n] = e(n)));
}, yd = /-\w/g, xt = Gi(
  (e) => e.replace(yd, (t) => t.slice(1).toUpperCase())
), _d = /\B([A-Z])/g, Dn = Gi(
  (e) => e.replace(_d, "-$1").toLowerCase()
), Yi = Gi((e) => e.charAt(0).toUpperCase() + e.slice(1)), gr = Gi(
  (e) => e ? `on${Yi(e)}` : ""
), Jt = (e, t) => !Object.is(e, t), fi = (e, ...t) => {
  for (let n = 0; n < e.length; n++)
    e[n](...t);
}, Ta = (e, t, n, o = !1) => {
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
let Xs;
const Xi = () => Xs || (Xs = typeof globalThis < "u" ? globalThis : typeof self < "u" ? self : typeof window < "u" ? window : typeof global < "u" ? global : {});
function it(e) {
  if (_e(e)) {
    const t = {};
    for (let n = 0; n < e.length; n++) {
      const o = e[n], i = Ye(o) ? Sd(o) : it(o);
      if (i)
        for (const r in i)
          t[r] = i[r];
    }
    return t;
  } else if (Ye(e) || Be(e))
    return e;
}
const wd = /;(?![^(]*\))/g, bd = /:([^]+)/, xd = /\/\*[^]*?\*\//g;
function Sd(e) {
  const t = {};
  return e.replace(xd, "").split(wd).forEach((n) => {
    if (n) {
      const o = n.split(bd);
      o.length > 1 && (t[o[0].trim()] = o[1].trim());
    }
  }), t;
}
function Qe(e) {
  let t = "";
  if (Ye(e))
    t = e;
  else if (_e(e))
    for (let n = 0; n < e.length; n++) {
      const o = Qe(e[n]);
      o && (t += o + " ");
    }
  else if (Be(e))
    for (const n in e)
      e[n] && (t += n + " ");
  return t.trim();
}
function Ks(e) {
  if (!e) return null;
  let { class: t, style: n } = e;
  return t && !Ye(t) && (e.class = Qe(t)), n && (e.style = it(n)), e;
}
const Ed = "itemscope,allowfullscreen,formnovalidate,ismap,nomodule,novalidate,readonly", Cd = /* @__PURE__ */ ss(Ed);
function Ma(e) {
  return !!e || e === "";
}
function Nd(e, t) {
  if (e.length !== t.length) return !1;
  let n = !0;
  for (let o = 0; n && o < e.length; o++)
    n = Uo(e[o], t[o]);
  return n;
}
function Uo(e, t) {
  if (e === t) return !0;
  let n = Ws(e), o = Ws(t);
  if (n || o)
    return n && o ? e.getTime() === t.getTime() : !1;
  if (n = Nt(e), o = Nt(t), n || o)
    return e === t;
  if (n = _e(e), o = _e(t), n || o)
    return n && o ? Nd(e, t) : !1;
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
const Ia = (e) => !!(e && e.__v_isRef === !0), ne = (e) => Ye(e) ? e : e == null ? "" : _e(e) || Be(e) && (e.toString === Na || !Ee(e.toString)) ? Ia(e) ? ne(e.value) : JSON.stringify(e, $a, 2) : String(e), $a = (e, t) => Ia(t) ? $a(e, t.value) : Fn(t) ? {
  [`Map(${t.size})`]: [...t.entries()].reduce(
    (n, [o, i], r) => (n[vr(o, r) + " =>"] = i, n),
    {}
  )
} : io(t) ? {
  [`Set(${t.size})`]: [...t.values()].map((n) => vr(n))
} : Nt(t) ? vr(t) : Be(t) && !_e(t) && !ka(t) ? String(t) : t, vr = (e, t = "") => {
  var n;
  return (
    // Symbol.description in es2019+ so we need to cast here to pass
    // the lib: es2016 check
    Nt(e) ? `Symbol(${(n = e.description) != null ? n : t})` : e
  );
};
let rt;
class Pa {
  constructor(t = !1) {
    this.detached = t, this._active = !0, this._on = 0, this.effects = [], this.cleanups = [], this._isPaused = !1, this.parent = rt, !t && rt && (this.index = (rt.scopes || (rt.scopes = [])).push(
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
      const n = rt;
      try {
        return rt = this, t();
      } finally {
        rt = n;
      }
    }
  }
  /**
   * This should only be called on non-detached scopes
   * @internal
   */
  on() {
    ++this._on === 1 && (this.prevScope = rt, rt = this);
  }
  /**
   * This should only be called on non-detached scopes
   * @internal
   */
  off() {
    this._on > 0 && --this._on === 0 && (rt = this.prevScope, this.prevScope = void 0);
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
function Aa(e) {
  return new Pa(e);
}
function ds() {
  return rt;
}
function hi(e, t = !1) {
  rt && rt.cleanups.push(e);
}
let Ue;
const mr = /* @__PURE__ */ new WeakSet();
class Da {
  constructor(t) {
    this.fn = t, this.deps = void 0, this.depsTail = void 0, this.flags = 5, this.next = void 0, this.cleanup = void 0, this.scheduler = void 0, rt && rt.active && rt.effects.push(this);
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
    this.flags & 2 && !(this.flags & 32) || this.flags & 8 || Ra(this);
  }
  run() {
    if (!(this.flags & 1))
      return this.fn();
    this.flags |= 2, js(this), Va(this);
    const t = Ue, n = Ct;
    Ue = this, Ct = !0;
    try {
      return this.fn();
    } finally {
      Ba(this), Ue = t, Ct = n, this.flags &= -3;
    }
  }
  stop() {
    if (this.flags & 1) {
      for (let t = this.deps; t; t = t.nextDep)
        ps(t);
      this.deps = this.depsTail = void 0, js(this), this.onStop && this.onStop(), this.flags &= -2;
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
let Oa = 0, mo, yo;
function Ra(e, t = !1) {
  if (e.flags |= 8, t) {
    e.next = yo, yo = e;
    return;
  }
  e.next = mo, mo = e;
}
function fs() {
  Oa++;
}
function hs() {
  if (--Oa > 0)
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
function Va(e) {
  for (let t = e.deps; t; t = t.nextDep)
    t.version = -1, t.prevActiveLink = t.dep.activeLink, t.dep.activeLink = t;
}
function Ba(e) {
  let t, n = e.depsTail, o = n;
  for (; o; ) {
    const i = o.prevDep;
    o.version === -1 ? (o === n && (n = i), ps(o), kd(o)) : t = o, o.dep.activeLink = o.prevActiveLink, o.prevActiveLink = void 0, o = i;
  }
  e.deps = t, e.depsTail = n;
}
function Or(e) {
  for (let t = e.deps; t; t = t.nextDep)
    if (t.dep.version !== t.version || t.dep.computed && (za(t.dep.computed) || t.dep.version !== t.version))
      return !0;
  return !!e._dirty;
}
function za(e) {
  if (e.flags & 4 && !(e.flags & 16) || (e.flags &= -17, e.globalVersion === ko) || (e.globalVersion = ko, !e.isSSR && e.flags & 128 && (!e.deps && !e._dirty || !Or(e))))
    return;
  e.flags |= 2;
  const t = e.dep, n = Ue, o = Ct;
  Ue = e, Ct = !0;
  try {
    Va(e);
    const i = e.fn(e._value);
    (t.version === 0 || Jt(i, e._value)) && (e.flags |= 128, e._value = i, t.version++);
  } catch (i) {
    throw t.version++, i;
  } finally {
    Ue = n, Ct = o, Ba(e), e.flags &= -3;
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
function kd(e) {
  const { prevDep: t, nextDep: n } = e;
  t && (t.nextDep = n, e.prevDep = void 0), n && (n.prevDep = t, e.nextDep = void 0);
}
let Ct = !0;
const Ha = [];
function en() {
  Ha.push(Ct), Ct = !1;
}
function tn() {
  const e = Ha.pop();
  Ct = e === void 0 ? !0 : e;
}
function js(e) {
  const { cleanup: t } = e;
  if (e.cleanup = void 0, t) {
    const n = Ue;
    Ue = void 0;
    try {
      t();
    } finally {
      Ue = n;
    }
  }
}
let ko = 0;
class Td {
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
    if (!Ue || !Ct || Ue === this.computed)
      return;
    let n = this.activeLink;
    if (n === void 0 || n.sub !== Ue)
      n = this.activeLink = new Td(Ue, this), Ue.deps ? (n.prevDep = Ue.depsTail, Ue.depsTail.nextDep = n, Ue.depsTail = n) : Ue.deps = Ue.depsTail = n, La(n);
    else if (n.version === -1 && (n.version = this.version, n.nextDep)) {
      const o = n.nextDep;
      o.prevDep = n.prevDep, n.prevDep && (n.prevDep.nextDep = o), n.prevDep = Ue.depsTail, n.nextDep = void 0, Ue.depsTail.nextDep = n, Ue.depsTail = n, Ue.deps === n && (Ue.deps = o);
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
function La(e) {
  if (e.dep.sc++, e.sub.flags & 4) {
    const t = e.dep.computed;
    if (t && !e.dep.subs) {
      t.flags |= 20;
      for (let o = t.deps; o; o = o.nextDep)
        La(o);
    }
    const n = e.dep.subs;
    n !== e && (e.prevSub = n, n && (n.nextSub = e)), e.dep.subs = e;
  }
}
const Si = /* @__PURE__ */ new WeakMap(), kn = /* @__PURE__ */ Symbol(
  ""
), Rr = /* @__PURE__ */ Symbol(
  ""
), To = /* @__PURE__ */ Symbol(
  ""
);
function st(e, t, n) {
  if (Ct && Ue) {
    let o = Si.get(e);
    o || Si.set(e, o = /* @__PURE__ */ new Map());
    let i = o.get(n);
    i || (o.set(n, i = new Ki()), i.map = o, i.key = n), i.track();
  }
}
function Xt(e, t, n, o, i, r) {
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
      s.forEach((f, g) => {
        (g === "length" || g === To || !Nt(g) && g >= c) && l(f);
      });
    } else
      switch ((n !== void 0 || s.has(void 0)) && l(s.get(n)), u && l(s.get(To)), t) {
        case "add":
          a ? u && l(s.get("length")) : (l(s.get(kn)), Fn(e) && l(s.get(Rr)));
          break;
        case "delete":
          a || (l(s.get(kn)), Fn(e) && l(s.get(Rr)));
          break;
        case "set":
          Fn(e) && l(s.get(kn));
          break;
      }
  }
  hs();
}
function Md(e, t) {
  const n = Si.get(e);
  return n && n.get(t);
}
function Rn(e) {
  const t = Ae(e);
  return t === e ? t : (st(t, "iterate", To), wt(e) ? t : t.map(nt));
}
function ji(e) {
  return st(e = Ae(e), "iterate", To), e;
}
const Id = {
  __proto__: null,
  [Symbol.iterator]() {
    return yr(this, Symbol.iterator, nt);
  },
  concat(...e) {
    return Rn(this).concat(
      ...e.map((t) => _e(t) ? Rn(t) : t)
    );
  },
  entries() {
    return yr(this, "entries", (e) => (e[1] = nt(e[1]), e));
  },
  every(e, t) {
    return Gt(this, "every", e, t, void 0, arguments);
  },
  filter(e, t) {
    return Gt(this, "filter", e, t, (n) => n.map(nt), arguments);
  },
  find(e, t) {
    return Gt(this, "find", e, t, nt, arguments);
  },
  findIndex(e, t) {
    return Gt(this, "findIndex", e, t, void 0, arguments);
  },
  findLast(e, t) {
    return Gt(this, "findLast", e, t, nt, arguments);
  },
  findLastIndex(e, t) {
    return Gt(this, "findLastIndex", e, t, void 0, arguments);
  },
  // flat, flatMap could benefit from ARRAY_ITERATE but are not straight-forward to implement
  forEach(e, t) {
    return Gt(this, "forEach", e, t, void 0, arguments);
  },
  includes(...e) {
    return _r(this, "includes", e);
  },
  indexOf(...e) {
    return _r(this, "indexOf", e);
  },
  join(e) {
    return Rn(this).join(e);
  },
  // keys() iterator only reads `length`, no optimization required
  lastIndexOf(...e) {
    return _r(this, "lastIndexOf", e);
  },
  map(e, t) {
    return Gt(this, "map", e, t, void 0, arguments);
  },
  pop() {
    return lo(this, "pop");
  },
  push(...e) {
    return lo(this, "push", e);
  },
  reduce(e, ...t) {
    return Zs(this, "reduce", e, t);
  },
  reduceRight(e, ...t) {
    return Zs(this, "reduceRight", e, t);
  },
  shift() {
    return lo(this, "shift");
  },
  // slice could use ARRAY_ITERATE but also seems to beg for range tracking
  some(e, t) {
    return Gt(this, "some", e, t, void 0, arguments);
  },
  splice(...e) {
    return lo(this, "splice", e);
  },
  toReversed() {
    return Rn(this).toReversed();
  },
  toSorted(e) {
    return Rn(this).toSorted(e);
  },
  toSpliced(...e) {
    return Rn(this).toSpliced(...e);
  },
  unshift(...e) {
    return lo(this, "unshift", e);
  },
  values() {
    return yr(this, "values", nt);
  }
};
function yr(e, t, n) {
  const o = ji(e), i = o[t]();
  return o !== e && !wt(e) && (i._next = i.next, i.next = () => {
    const r = i._next();
    return r.done || (r.value = n(r.value)), r;
  }), i;
}
const $d = Array.prototype;
function Gt(e, t, n, o, i, r) {
  const s = ji(e), l = s !== e && !wt(e), a = s[t];
  if (a !== $d[t]) {
    const f = a.apply(e, r);
    return l ? nt(f) : f;
  }
  let u = n;
  s !== e && (l ? u = function(f, g) {
    return n.call(this, nt(f), g, e);
  } : n.length > 2 && (u = function(f, g) {
    return n.call(this, f, g, e);
  }));
  const c = a.call(s, u, o);
  return l && i ? i(c) : c;
}
function Zs(e, t, n, o) {
  const i = ji(e);
  let r = n;
  return i !== e && (wt(e) ? n.length > 3 && (r = function(s, l, a) {
    return n.call(this, s, l, a, e);
  }) : r = function(s, l, a) {
    return n.call(this, s, nt(l), a, e);
  }), i[t](r, ...o);
}
function _r(e, t, n) {
  const o = Ae(e);
  st(o, "iterate", To);
  const i = o[t](...n);
  return (i === -1 || i === !1) && ms(n[0]) ? (n[0] = Ae(n[0]), o[t](...n)) : i;
}
function lo(e, t, n = []) {
  en(), fs();
  const o = Ae(e)[t].apply(e, n);
  return hs(), tn(), o;
}
const Pd = /* @__PURE__ */ ss("__proto__,__v_isRef,__isVue"), Fa = new Set(
  /* @__PURE__ */ Object.getOwnPropertyNames(Symbol).filter((e) => e !== "arguments" && e !== "caller").map((e) => Symbol[e]).filter(Nt)
);
function Ad(e) {
  Nt(e) || (e = String(e));
  const t = Ae(this);
  return st(t, "has", e), t.hasOwnProperty(e);
}
class Ua {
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
      return o === (i ? r ? Ud : Xa : r ? Wa : Ya).get(t) || // receiver is not the reactive proxy, but has the same prototype
      // this means the receiver is a user proxy of the reactive proxy
      Object.getPrototypeOf(t) === Object.getPrototypeOf(o) ? t : void 0;
    const s = _e(t);
    if (!i) {
      let a;
      if (s && (a = Id[n]))
        return a;
      if (n === "hasOwnProperty")
        return Ad;
    }
    const l = Reflect.get(
      t,
      n,
      // if this is a proxy wrapping a ref, return methods using the raw ref
      // as receiver so that we don't have to call `toRaw` on the ref in all
      // its class methods
      Xe(t) ? t : o
    );
    if ((Nt(n) ? Fa.has(n) : Pd(n)) || (i || st(t, "get", n), r))
      return l;
    if (Xe(l)) {
      const a = s && us(n) ? l : l.value;
      return i && Be(a) ? Ei(a) : a;
    }
    return Be(l) ? i ? Ei(l) : Zi(l) : l;
  }
}
class Ga extends Ua {
  constructor(t = !1) {
    super(!1, t);
  }
  set(t, n, o, i) {
    let r = t[n];
    if (!this._isShallow) {
      const a = hn(r);
      if (!wt(o) && !hn(o) && (r = Ae(r), o = Ae(o)), !_e(t) && Xe(r) && !Xe(o))
        return a || (r.value = o), !0;
    }
    const s = _e(t) && us(n) ? Number(n) < t.length : De(t, n), l = Reflect.set(
      t,
      n,
      o,
      Xe(t) ? t : i
    );
    return t === Ae(i) && (s ? Jt(o, r) && Xt(t, "set", n, o) : Xt(t, "add", n, o)), l;
  }
  deleteProperty(t, n) {
    const o = De(t, n);
    t[n];
    const i = Reflect.deleteProperty(t, n);
    return i && o && Xt(t, "delete", n, void 0), i;
  }
  has(t, n) {
    const o = Reflect.has(t, n);
    return (!Nt(n) || !Fa.has(n)) && st(t, "has", n), o;
  }
  ownKeys(t) {
    return st(
      t,
      "iterate",
      _e(t) ? "length" : kn
    ), Reflect.ownKeys(t);
  }
}
class Dd extends Ua {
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
const Od = /* @__PURE__ */ new Ga(), Rd = /* @__PURE__ */ new Dd(), Vd = /* @__PURE__ */ new Ga(!0);
const Vr = (e) => e, Jo = (e) => Reflect.getPrototypeOf(e);
function Bd(e, t, n) {
  return function(...o) {
    const i = this.__v_raw, r = Ae(i), s = Fn(r), l = e === "entries" || e === Symbol.iterator && s, a = e === "keys" && s, u = i[e](...o), c = n ? Vr : t ? Ci : nt;
    return !t && st(
      r,
      "iterate",
      a ? Rr : kn
    ), {
      // iterator protocol
      next() {
        const { value: f, done: g } = u.next();
        return g ? { value: f, done: g } : {
          value: l ? [c(f[0]), c(f[1])] : c(f),
          done: g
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
function zd(e, t) {
  const n = {
    get(i) {
      const r = this.__v_raw, s = Ae(r), l = Ae(i);
      e || (Jt(i, l) && st(s, "get", i), st(s, "get", l));
      const { has: a } = Jo(s), u = t ? Vr : e ? Ci : nt;
      if (a.call(s, i))
        return u(r.get(i));
      if (a.call(s, l))
        return u(r.get(l));
      r !== s && r.get(i);
    },
    get size() {
      const i = this.__v_raw;
      return !e && st(Ae(i), "iterate", kn), i.size;
    },
    has(i) {
      const r = this.__v_raw, s = Ae(r), l = Ae(i);
      return e || (Jt(i, l) && st(s, "has", i), st(s, "has", l)), i === l ? r.has(i) : r.has(i) || r.has(l);
    },
    forEach(i, r) {
      const s = this, l = s.__v_raw, a = Ae(l), u = t ? Vr : e ? Ci : nt;
      return !e && st(a, "iterate", kn), l.forEach((c, f) => i.call(r, u(c), u(f), s));
    }
  };
  return at(
    n,
    e ? {
      add: Qo("add"),
      set: Qo("set"),
      delete: Qo("delete"),
      clear: Qo("clear")
    } : {
      add(i) {
        !t && !wt(i) && !hn(i) && (i = Ae(i));
        const r = Ae(this);
        return Jo(r).has.call(r, i) || (r.add(i), Xt(r, "add", i, i)), this;
      },
      set(i, r) {
        !t && !wt(r) && !hn(r) && (r = Ae(r));
        const s = Ae(this), { has: l, get: a } = Jo(s);
        let u = l.call(s, i);
        u || (i = Ae(i), u = l.call(s, i));
        const c = a.call(s, i);
        return s.set(i, r), u ? Jt(r, c) && Xt(s, "set", i, r) : Xt(s, "add", i, r), this;
      },
      delete(i) {
        const r = Ae(this), { has: s, get: l } = Jo(r);
        let a = s.call(r, i);
        a || (i = Ae(i), a = s.call(r, i)), l && l.call(r, i);
        const u = r.delete(i);
        return a && Xt(r, "delete", i, void 0), u;
      },
      clear() {
        const i = Ae(this), r = i.size !== 0, s = i.clear();
        return r && Xt(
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
    n[i] = Bd(i, e, t);
  }), n;
}
function gs(e, t) {
  const n = zd(e, t);
  return (o, i, r) => i === "__v_isReactive" ? !e : i === "__v_isReadonly" ? e : i === "__v_raw" ? o : Reflect.get(
    De(n, i) && i in o ? n : o,
    i,
    r
  );
}
const Hd = {
  get: /* @__PURE__ */ gs(!1, !1)
}, Ld = {
  get: /* @__PURE__ */ gs(!1, !0)
}, Fd = {
  get: /* @__PURE__ */ gs(!0, !1)
};
const Ya = /* @__PURE__ */ new WeakMap(), Wa = /* @__PURE__ */ new WeakMap(), Xa = /* @__PURE__ */ new WeakMap(), Ud = /* @__PURE__ */ new WeakMap();
function Gd(e) {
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
function Yd(e) {
  return e.__v_skip || !Object.isExtensible(e) ? 0 : Gd(md(e));
}
function Zi(e) {
  return hn(e) ? e : vs(
    e,
    !1,
    Od,
    Hd,
    Ya
  );
}
function Wd(e) {
  return vs(
    e,
    !1,
    Vd,
    Ld,
    Wa
  );
}
function Ei(e) {
  return vs(
    e,
    !0,
    Rd,
    Fd,
    Xa
  );
}
function vs(e, t, n, o, i) {
  if (!Be(e) || e.__v_raw && !(t && e.__v_isReactive))
    return e;
  const r = Yd(e);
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
function Un(e) {
  return hn(e) ? Un(e.__v_raw) : !!(e && e.__v_isReactive);
}
function hn(e) {
  return !!(e && e.__v_isReadonly);
}
function wt(e) {
  return !!(e && e.__v_isShallow);
}
function ms(e) {
  return e ? !!e.__v_raw : !1;
}
function Ae(e) {
  const t = e && e.__v_raw;
  return t ? Ae(t) : e;
}
function _o(e) {
  return !De(e, "__v_skip") && Object.isExtensible(e) && Ta(e, "__v_skip", !0), e;
}
const nt = (e) => Be(e) ? Zi(e) : e, Ci = (e) => Be(e) ? Ei(e) : e;
function Xe(e) {
  return e ? e.__v_isRef === !0 : !1;
}
function ye(e) {
  return Ka(e, !1);
}
function fn(e) {
  return Ka(e, !0);
}
function Ka(e, t) {
  return Xe(e) ? e : new Xd(e, t);
}
class Xd {
  constructor(t, n) {
    this.dep = new Ki(), this.__v_isRef = !0, this.__v_isShallow = !1, this._rawValue = n ? t : Ae(t), this._value = n ? t : nt(t), this.__v_isShallow = n;
  }
  get value() {
    return this.dep.track(), this._value;
  }
  set value(t) {
    const n = this._rawValue, o = this.__v_isShallow || wt(t) || hn(t);
    t = o ? t : Ae(t), Jt(t, n) && (this._rawValue = t, this._value = o ? t : nt(t), this.dep.trigger());
  }
}
function se(e) {
  return Xe(e) ? e.value : e;
}
function ke(e) {
  return Ee(e) ? e() : se(e);
}
const Kd = {
  get: (e, t, n) => t === "__v_raw" ? e : se(Reflect.get(e, t, n)),
  set: (e, t, n, o) => {
    const i = e[t];
    return Xe(i) && !Xe(n) ? (i.value = n, !0) : Reflect.set(e, t, n, o);
  }
};
function ja(e) {
  return Un(e) ? e : new Proxy(e, Kd);
}
class jd {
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
function Zd(e) {
  return new jd(e);
}
function qd(e) {
  const t = _e(e) ? new Array(e.length) : {};
  for (const n in e)
    t[n] = Za(e, n);
  return t;
}
class Jd {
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
    return Md(Ae(this._object), this._key);
  }
}
class Qd {
  constructor(t) {
    this._getter = t, this.__v_isRef = !0, this.__v_isReadonly = !0, this._value = void 0;
  }
  get value() {
    return this._value = this._getter();
  }
}
function Ve(e, t, n) {
  return Xe(e) ? e : Ee(e) ? new Qd(e) : Be(e) && arguments.length > 1 ? Za(e, t, n) : ye(e);
}
function Za(e, t, n) {
  const o = e[t];
  return Xe(o) ? o : new Jd(e, t, n);
}
class ef {
  constructor(t, n, o) {
    this.fn = t, this.setter = n, this._value = void 0, this.dep = new Ki(this), this.__v_isRef = !0, this.deps = void 0, this.depsTail = void 0, this.flags = 16, this.globalVersion = ko - 1, this.next = void 0, this.effect = this, this.__v_isReadonly = !n, this.isSSR = o;
  }
  /**
   * @internal
   */
  notify() {
    if (this.flags |= 16, !(this.flags & 8) && // avoid infinite self recursion
    Ue !== this)
      return Ra(this, !0), !0;
  }
  get value() {
    const t = this.dep.track();
    return za(this), t && (t.version = this.dep.version), this._value;
  }
  set value(t) {
    this.setter && this.setter(t);
  }
}
function tf(e, t, n = !1) {
  let o, i;
  return Ee(e) ? o = e : (o = e.get, i = e.set), new ef(o, i, n);
}
const ei = {}, Ni = /* @__PURE__ */ new WeakMap();
let Sn;
function nf(e, t = !1, n = Sn) {
  if (n) {
    let o = Ni.get(n);
    o || Ni.set(n, o = []), o.push(e);
  }
}
function of(e, t, n = He) {
  const { immediate: o, deep: i, once: r, scheduler: s, augmentJob: l, call: a } = n, u = (N) => i ? N : wt(N) || i === !1 || i === 0 ? Kt(N, 1) : Kt(N);
  let c, f, g, y, k = !1, E = !1;
  if (Xe(e) ? (f = () => e.value, k = wt(e)) : Un(e) ? (f = () => u(e), k = !0) : _e(e) ? (E = !0, k = e.some((N) => Un(N) || wt(N)), f = () => e.map((N) => {
    if (Xe(N))
      return N.value;
    if (Un(N))
      return u(N);
    if (Ee(N))
      return a ? a(N, 2) : N();
  })) : Ee(e) ? t ? f = a ? () => a(e, 2) : e : f = () => {
    if (g) {
      en();
      try {
        g();
      } finally {
        tn();
      }
    }
    const N = Sn;
    Sn = c;
    try {
      return a ? a(e, 3, [y]) : e(y);
    } finally {
      Sn = N;
    }
  } : f = Rt, t && i) {
    const N = f, Y = i === !0 ? 1 / 0 : i;
    f = () => Kt(N(), Y);
  }
  const M = ds(), $ = () => {
    c.stop(), M && M.active && as(M.effects, c);
  };
  if (r && t) {
    const N = t;
    t = (...Y) => {
      N(...Y), $();
    };
  }
  let V = E ? new Array(e.length).fill(ei) : ei;
  const S = (N) => {
    if (!(!(c.flags & 1) || !c.dirty && !N))
      if (t) {
        const Y = c.run();
        if (i || k || (E ? Y.some((Z, q) => Jt(Z, V[q])) : Jt(Y, V))) {
          g && g();
          const Z = Sn;
          Sn = c;
          try {
            const q = [
              Y,
              // pass undefined as the old value when it's changed for the first time
              V === ei ? void 0 : E && V[0] === ei ? [] : V,
              y
            ];
            V = Y, a ? a(t, 3, q) : (
              // @ts-expect-error
              t(...q)
            );
          } finally {
            Sn = Z;
          }
        }
      } else
        c.run();
  };
  return l && l(S), c = new Da(f), c.scheduler = s ? () => s(S, !1) : S, y = (N) => nf(N, !1, c), g = c.onStop = () => {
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
function Kt(e, t = 1 / 0, n) {
  if (t <= 0 || !Be(e) || e.__v_skip || (n = n || /* @__PURE__ */ new Map(), (n.get(e) || 0) >= t))
    return e;
  if (n.set(e, t), t--, Xe(e))
    Kt(e.value, t, n);
  else if (_e(e))
    for (let o = 0; o < e.length; o++)
      Kt(e[o], t, n);
  else if (io(e) || Fn(e))
    e.forEach((o) => {
      Kt(o, t, n);
    });
  else if (ka(e)) {
    for (const o in e)
      Kt(e[o], t, n);
    for (const o of Object.getOwnPropertySymbols(e))
      Object.prototype.propertyIsEnumerable.call(e, o) && Kt(e[o], t, n);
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
function zt(e, t, n, o) {
  if (Ee(e)) {
    const i = Go(e, t, n, o);
    return i && Ca(i) && i.catch((r) => {
      qi(r, t, n);
    }), i;
  }
  if (_e(e)) {
    const i = [];
    for (let r = 0; r < e.length; r++)
      i.push(zt(e[r], t, n, o));
    return i;
  }
}
function qi(e, t, n, o = !0) {
  const i = t ? t.vnode : null, { errorHandler: r, throwUnhandledErrorInProduction: s } = t && t.appContext.config || He;
  if (t) {
    let l = t.parent;
    const a = t.proxy, u = `https://vuejs.org/error-reference/#runtime-${n}`;
    for (; l; ) {
      const c = l.ec;
      if (c) {
        for (let f = 0; f < c.length; f++)
          if (c[f](e, a, u) === !1)
            return;
      }
      l = l.parent;
    }
    if (r) {
      en(), Go(r, null, 10, [
        e,
        a,
        u
      ]), tn();
      return;
    }
  }
  rf(e, n, i, o, s);
}
function rf(e, t, n, o = !0, i = !1) {
  if (i)
    throw e;
  console.error(e);
}
const pt = [];
let $t = -1;
const Gn = [];
let an = null, zn = 0;
const qa = /* @__PURE__ */ Promise.resolve();
let ki = null;
function bt(e) {
  const t = ki || qa;
  return e ? t.then(this ? e.bind(this) : e) : t;
}
function sf(e) {
  let t = $t + 1, n = pt.length;
  for (; t < n; ) {
    const o = t + n >>> 1, i = pt[o], r = Mo(i);
    r < e || r === e && i.flags & 2 ? t = o + 1 : n = o;
  }
  return t;
}
function ys(e) {
  if (!(e.flags & 1)) {
    const t = Mo(e), n = pt[pt.length - 1];
    !n || // fast path when the job id is larger than the tail
    !(e.flags & 2) && t >= Mo(n) ? pt.push(e) : pt.splice(sf(t), 0, e), e.flags |= 1, Ja();
  }
}
function Ja() {
  ki || (ki = qa.then(eu));
}
function lf(e) {
  _e(e) ? Gn.push(...e) : an && e.id === -1 ? an.splice(zn + 1, 0, e) : e.flags & 1 || (Gn.push(e), e.flags |= 1), Ja();
}
function qs(e, t, n = $t + 1) {
  for (; n < pt.length; n++) {
    const o = pt[n];
    if (o && o.flags & 2) {
      if (e && o.id !== e.uid)
        continue;
      pt.splice(n, 1), n--, o.flags & 4 && (o.flags &= -2), o(), o.flags & 4 || (o.flags &= -2);
    }
  }
}
function Qa(e) {
  if (Gn.length) {
    const t = [...new Set(Gn)].sort(
      (n, o) => Mo(n) - Mo(o)
    );
    if (Gn.length = 0, an) {
      an.push(...t);
      return;
    }
    for (an = t, zn = 0; zn < an.length; zn++) {
      const n = an[zn];
      n.flags & 4 && (n.flags &= -2), n.flags & 8 || n(), n.flags &= -2;
    }
    an = null, zn = 0;
  }
}
const Mo = (e) => e.id == null ? e.flags & 2 ? -1 : 1 / 0 : e.id;
function eu(e) {
  try {
    for ($t = 0; $t < pt.length; $t++) {
      const t = pt[$t];
      t && !(t.flags & 8) && (t.flags & 4 && (t.flags &= -2), Go(
        t,
        t.i,
        t.i ? 15 : 14
      ), t.flags & 4 || (t.flags &= -2));
    }
  } finally {
    for (; $t < pt.length; $t++) {
      const t = pt[$t];
      t && (t.flags &= -2);
    }
    $t = -1, pt.length = 0, Qa(), ki = null, (pt.length || Gn.length) && eu();
  }
}
let ot = null, tu = null;
function Ti(e) {
  const t = ot;
  return ot = e, tu = e && e.type.__scopeId || null, t;
}
function yt(e, t = ot, n) {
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
function Je(e, t) {
  if (ot === null)
    return e;
  const n = nr(ot), o = e.dirs || (e.dirs = []);
  for (let i = 0; i < t.length; i++) {
    let [r, s, l, a = He] = t[i];
    r && (Ee(r) && (r = {
      mounted: r,
      updated: r
    }), r.deep && Kt(s), o.push({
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
function wn(e, t, n, o) {
  const i = e.dirs, r = t && t.dirs;
  for (let s = 0; s < i.length; s++) {
    const l = i[s];
    r && (l.oldValue = r[s].value);
    let a = l.dir[o];
    a && (en(), zt(a, n, 8, [
      e.el,
      l,
      e,
      t
    ]), tn());
  }
}
const nu = /* @__PURE__ */ Symbol("_vte"), af = (e) => e.__isTeleport, wo = (e) => e && (e.disabled || e.disabled === ""), Js = (e) => e && (e.defer || e.defer === ""), Qs = (e) => typeof SVGElement < "u" && e instanceof SVGElement, el = (e) => typeof MathMLElement == "function" && e instanceof MathMLElement, Br = (e, t) => {
  const n = e && e.to;
  return Ye(n) ? t ? t(n) : null : n;
}, ou = {
  name: "Teleport",
  __isTeleport: !0,
  process(e, t, n, o, i, r, s, l, a, u) {
    const {
      mc: c,
      pc: f,
      pbc: g,
      o: { insert: y, querySelector: k, createText: E, createComment: M }
    } = u, $ = wo(t.props);
    let { shapeFlag: V, children: S, dynamicChildren: N } = t;
    if (e == null) {
      const Y = t.el = E(""), Z = t.anchor = E("");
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
        const oe = t.target = Br(t.props, k), J = iu(oe, t, E, y);
        oe && (s !== "svg" && Qs(oe) ? s = "svg" : s !== "mathml" && el(oe) && (s = "mathml"), i && i.isCE && (i.ce._teleportTargets || (i.ce._teleportTargets = /* @__PURE__ */ new Set())).add(oe), $ || (q(oe, J), pi(t, !1)));
      };
      $ && (q(n, Z), pi(t, !0)), Js(t.props) ? (t.el.__isMounted = !1, ht(() => {
        X(), delete t.el.__isMounted;
      }, r)) : X();
    } else {
      if (Js(t.props) && e.el.__isMounted === !1) {
        ht(() => {
          ou.process(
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
      if (s === "svg" || Qs(Z) ? s = "svg" : (s === "mathml" || el(Z)) && (s = "mathml"), N ? (g(
        e.dynamicChildren,
        N,
        oe,
        i,
        r,
        s,
        l
      ), Ss(e, t, !0)) : a || f(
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
      target: f,
      props: g
    } = e;
    if (f && (i(u), i(c)), r && i(a), s & 16) {
      const y = r || !wo(g);
      for (let k = 0; k < l.length; k++) {
        const E = l[k];
        o(
          E,
          t,
          n,
          y,
          !!E.dynamicChildren
        );
      }
    }
  },
  move: ti,
  hydrate: uf
};
function ti(e, t, n, { o: { insert: o }, m: i }, r = 2) {
  r === 0 && o(e.targetAnchor, t, n);
  const { el: s, anchor: l, shapeFlag: a, children: u, props: c } = e, f = r === 2;
  if (f && o(s, t, n), (!f || wo(c)) && a & 16)
    for (let g = 0; g < u.length; g++)
      i(
        u[g],
        t,
        n,
        2
      );
  f && o(l, t, n);
}
function uf(e, t, n, o, i, r, {
  o: { nextSibling: s, parentNode: l, querySelector: a, insert: u, createText: c }
}, f) {
  function g(E, M, $, V) {
    M.anchor = f(
      s(E),
      M,
      l(E),
      n,
      o,
      i,
      r
    ), M.targetStart = $, M.targetAnchor = V;
  }
  const y = t.target = Br(
    t.props,
    a
  ), k = wo(t.props);
  if (y) {
    const E = y._lpa || y.firstChild;
    if (t.shapeFlag & 16)
      if (k)
        g(
          e,
          t,
          E,
          E && s(E)
        );
      else {
        t.anchor = s(e);
        let M = E;
        for (; M; ) {
          if (M && M.nodeType === 8) {
            if (M.data === "teleport start anchor")
              t.targetStart = M;
            else if (M.data === "teleport anchor") {
              t.targetAnchor = M, y._lpa = t.targetAnchor && s(t.targetAnchor);
              break;
            }
          }
          M = s(M);
        }
        t.targetAnchor || iu(y, t, c, u), f(
          E && s(E),
          t,
          y,
          n,
          o,
          i,
          r
        );
      }
    pi(t, k);
  } else k && t.shapeFlag & 16 && g(e, t, e, s(e));
  return t.anchor && s(t.anchor);
}
const cf = ou;
function pi(e, t) {
  const n = e.ctx;
  if (n && n.ut) {
    let o, i;
    for (t ? (o = e.el, i = e.anchor) : (o = e.targetStart, i = e.targetAnchor); o && o !== i; )
      o.nodeType === 1 && o.setAttribute("data-v-owner", n.uid), o = o.nextSibling;
    n.ut();
  }
}
function iu(e, t, n, o) {
  const i = t.targetStart = n(""), r = t.targetAnchor = n("");
  return i[nu] = r, e && (o(i, e), o(r, e)), r;
}
const df = /* @__PURE__ */ Symbol("_leaveCb");
function _s(e, t) {
  e.shapeFlag & 6 && e.component ? (e.transition = t, _s(e.component.subTree, t)) : e.shapeFlag & 128 ? (e.ssContent.transition = t.clone(e.ssContent), e.ssFallback.transition = t.clone(e.ssFallback)) : e.transition = t;
}
// @__NO_SIDE_EFFECTS__
function Le(e, t) {
  return Ee(e) ? (
    // #8236: extend call and options.name access are considered side-effects
    // by Rollup, so we have to wrap it in a pure-annotated IIFE.
    at({ name: e.name }, t, { setup: e })
  ) : e;
}
function ru(e) {
  e.ids = [e.ids[0] + e.ids[2]++ + "-", 0, 0];
}
const Mi = /* @__PURE__ */ new WeakMap();
function bo(e, t, n, o, i = !1) {
  if (_e(e)) {
    e.forEach(
      (k, E) => bo(
        k,
        t && (_e(t) ? t[E] : t),
        n,
        o,
        i
      )
    );
    return;
  }
  if (Yn(o) && !i) {
    o.shapeFlag & 512 && o.type.__asyncResolved && o.component.subTree.component && bo(e, t, n, o.component.subTree);
    return;
  }
  const r = o.shapeFlag & 4 ? nr(o.component) : o.el, s = i ? null : r, { i: l, r: a } = e, u = t && t.r, c = l.refs === He ? l.refs = {} : l.refs, f = l.setupState, g = Ae(f), y = f === He ? Ea : (k) => De(g, k);
  if (u != null && u !== a) {
    if (tl(t), Ye(u))
      c[u] = null, y(u) && (f[u] = null);
    else if (Xe(u)) {
      u.value = null;
      const k = t;
      k.k && (c[k.k] = null);
    }
  }
  if (Ee(a))
    Go(a, l, 12, [s, c]);
  else {
    const k = Ye(a), E = Xe(a);
    if (k || E) {
      const M = () => {
        if (e.f) {
          const $ = k ? y(a) ? f[a] : c[a] : a.value;
          if (i)
            _e($) && as($, r);
          else if (_e($))
            $.includes(r) || $.push(r);
          else if (k)
            c[a] = [r], y(a) && (f[a] = c[a]);
          else {
            const V = [r];
            a.value = V, e.k && (c[e.k] = V);
          }
        } else k ? (c[a] = s, y(a) && (f[a] = s)) : E && (a.value = s, e.k && (c[e.k] = s));
      };
      if (s) {
        const $ = () => {
          M(), Mi.delete(e);
        };
        $.id = -1, Mi.set(e, $), ht($, n);
      } else
        tl(e), M();
    }
  }
}
function tl(e) {
  const t = Mi.get(e);
  t && (t.flags |= 8, Mi.delete(e));
}
Xi().requestIdleCallback;
Xi().cancelIdleCallback;
const Yn = (e) => !!e.type.__asyncLoader, su = (e) => e.type.__isKeepAlive;
function ff(e, t) {
  lu(e, "a", t);
}
function hf(e, t) {
  lu(e, "da", t);
}
function lu(e, t, n = lt) {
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
      su(i.parent.vnode) && pf(o, t, n, i), i = i.parent;
  }
}
function pf(e, t, n, o) {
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
function Ji(e, t, n = lt, o = !1) {
  if (n) {
    const i = n[e] || (n[e] = []), r = t.__weh || (t.__weh = (...s) => {
      en();
      const l = Yo(n), a = zt(t, n, e, s);
      return l(), tn(), a;
    });
    return o ? i.unshift(r) : i.push(r), r;
  }
}
const rn = (e) => (t, n = lt) => {
  (!$o || e === "sp") && Ji(e, (...o) => t(...o), n);
}, au = rn("bm"), Ht = rn("m"), gf = rn(
  "bu"
), vf = rn("u"), Qi = rn(
  "bum"
), ws = rn("um"), mf = rn(
  "sp"
), yf = rn("rtg"), _f = rn("rtc");
function wf(e, t = lt) {
  Ji("ec", e, t);
}
const uu = "components";
function cu(e, t) {
  return fu(uu, e, !0, t) || e;
}
const du = /* @__PURE__ */ Symbol.for("v-ndc");
function Hn(e) {
  return Ye(e) ? fu(uu, e, !1) || e : e || du;
}
function fu(e, t, n = !0, o = !1) {
  const i = ot || lt;
  if (i) {
    const r = i.type;
    {
      const l = lh(
        r,
        !1
      );
      if (l && (l === t || l === xt(t) || l === Yi(xt(t))))
        return r;
    }
    const s = (
      // local registration
      // check instance[type] first which is resolved for options API
      nl(i[e] || r[e], t) || // global registration
      nl(i.appContext[e], t)
    );
    return !s && o ? r : s;
  }
}
function nl(e, t) {
  return e && (e[t] || e[xt(t)] || e[Yi(xt(t))]);
}
function ze(e, t, n, o) {
  let i;
  const r = n && n[o], s = _e(e);
  if (s || Ye(e)) {
    const l = s && Un(e);
    let a = !1, u = !1;
    l && (a = !wt(e), u = hn(e), e = ji(e)), i = new Array(e.length);
    for (let c = 0, f = e.length; c < f; c++)
      i[c] = t(
        a ? u ? Ci(nt(e[c])) : nt(e[c]) : e[c],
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
function Ge(e, t, n = {}, o, i) {
  if (ot.ce || ot.parent && Yn(ot.parent) && ot.parent.ce) {
    const u = Object.keys(n).length > 0;
    return t !== "default" && (n.name = t), D(), We(
      pe,
      null,
      [Me("slot", n, o && o())],
      u ? -2 : 64
    );
  }
  let r = e[t];
  r && r._c && (r._d = !1), D();
  const s = r && hu(r(n)), l = n.key || // slot content array of a dynamic conditional slot may have a branch
  // key attached in the `createSlots` helper, respect that
  s && s.key, a = We(
    pe,
    {
      key: (l && !Nt(l) ? l : `_${t}`) + // #7256 force differentiate fallback content from actual content
      (!s && o ? "_fb" : "")
    },
    s || (o ? o() : []),
    s && e._ === 1 ? 64 : -2
  );
  return a.scopeId && (a.slotScopeIds = [a.scopeId + "-s"]), r && r._c && (r._d = !0), a;
}
function hu(e) {
  return e.some((t) => Io(t) ? !(t.type === nn || t.type === pe && !hu(t.children)) : !0) ? e : null;
}
const zr = (e) => e ? Au(e) ? nr(e) : zr(e.parent) : null, xo = (
  // Move PURE marker to new line to workaround compiler discarding it
  // due to type annotation
  /* @__PURE__ */ at(/* @__PURE__ */ Object.create(null), {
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
    $options: (e) => vu(e),
    $forceUpdate: (e) => e.f || (e.f = () => {
      ys(e.update);
    }),
    $nextTick: (e) => e.n || (e.n = bt.bind(e.proxy)),
    $watch: (e) => Gf.bind(e)
  })
), wr = (e, t) => e !== He && !e.__isScriptSetup && De(e, t), bf = {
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
        if (i !== He && De(i, t))
          return s[t] = 2, i[t];
        if (
          // only cache other properties when instance has declared (thus stable)
          // props
          (u = e.propsOptions[0]) && De(u, t)
        )
          return s[t] = 3, r[t];
        if (n !== He && De(n, t))
          return s[t] = 4, n[t];
        Hr && (s[t] = 0);
      }
    }
    const c = xo[t];
    let f, g;
    if (c)
      return t === "$attrs" && st(e.attrs, "get", ""), c(e);
    if (
      // css module (injected by vue-loader)
      (f = l.__cssModules) && (f = f[t])
    )
      return f;
    if (n !== He && De(n, t))
      return s[t] = 4, n[t];
    if (
      // global properties
      g = a.config.globalProperties, De(g, t)
    )
      return g[t];
  },
  set({ _: e }, t, n) {
    const { data: o, setupState: i, ctx: r } = e;
    return wr(i, t) ? (i[t] = n, !0) : o !== He && De(o, t) ? (o[t] = n, !0) : De(e.props, t) || t[0] === "$" && t.slice(1) in e ? !1 : (r[t] = n, !0);
  },
  has({
    _: { data: e, setupState: t, accessCache: n, ctx: o, appContext: i, propsOptions: r, type: s }
  }, l) {
    let a, u;
    return !!(n[l] || e !== He && l[0] !== "$" && De(e, l) || wr(t, l) || (a = r[0]) && De(a, l) || De(o, l) || De(xo, l) || De(i.config.globalProperties, l) || (u = s.__cssModules) && u[l]);
  },
  defineProperty(e, t, n) {
    return n.get != null ? e._.accessCache[t] = 0 : De(n, "value") && this.set(e, t, n.value, null), Reflect.defineProperty(e, t, n);
  }
};
function xf() {
  return pu().slots;
}
function Sf() {
  return pu().attrs;
}
function pu(e) {
  const t = vn();
  return t.setupContext || (t.setupContext = Ou(t));
}
function ol(e) {
  return _e(e) ? e.reduce(
    (t, n) => (t[n] = null, t),
    {}
  ) : e;
}
function Ef(e, t) {
  const n = {};
  for (const o in e)
    t.includes(o) || Object.defineProperty(n, o, {
      enumerable: !0,
      get: () => e[o]
    });
  return n;
}
let Hr = !0;
function Cf(e) {
  const t = vu(e), n = e.proxy, o = e.ctx;
  Hr = !1, t.beforeCreate && il(t.beforeCreate, e, "bc");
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
    beforeMount: f,
    mounted: g,
    beforeUpdate: y,
    updated: k,
    activated: E,
    deactivated: M,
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
  if (u && Nf(u, o, null), s)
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
      const F = r[L], Q = Ee(F) ? F.bind(n, n) : Ee(F.get) ? F.get.bind(n, n) : Rt, ee = !Ee(F) && Ee(F.set) ? F.set.bind(n) : Rt, ie = ve({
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
      gu(l[L], o, n, L);
  if (a) {
    const L = Ee(a) ? a.call(n) : a;
    Reflect.ownKeys(L).forEach((F) => {
      In(F, L[F]);
    });
  }
  c && il(c, e, "c");
  function A(L, F) {
    _e(F) ? F.forEach((Q) => L(Q.bind(n))) : F && L(F.bind(n));
  }
  if (A(au, f), A(Ht, g), A(gf, y), A(vf, k), A(ff, E), A(hf, M), A(wf, X), A(_f, Z), A(yf, q), A(Qi, V), A(ws, N), A(mf, oe), _e(J))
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
  Y && e.render === Rt && (e.render = Y), W != null && (e.inheritAttrs = W), P && (e.components = P), ce && (e.directives = ce), oe && ru(e);
}
function Nf(e, t, n = Rt) {
  _e(e) && (e = Lr(e));
  for (const o in e) {
    const i = e[o];
    let r;
    Be(i) ? "default" in i ? r = Vt(
      i.from || o,
      i.default,
      !0
    ) : r = Vt(i.from || o) : r = Vt(i), Xe(r) ? Object.defineProperty(t, o, {
      enumerable: !0,
      configurable: !0,
      get: () => r.value,
      set: (s) => r.value = s
    }) : t[o] = r;
  }
}
function il(e, t, n) {
  zt(
    _e(e) ? e.map((o) => o.bind(t.proxy)) : e.bind(t.proxy),
    t,
    n
  );
}
function gu(e, t, n, o) {
  let i = o.includes(".") ? Tu(n, o) : () => n[o];
  if (Ye(e)) {
    const r = t[e];
    Ee(r) && Te(i, r);
  } else if (Ee(e))
    Te(i, e.bind(n));
  else if (Be(e))
    if (_e(e))
      e.forEach((r) => gu(r, t, n, o));
    else {
      const r = Ee(e.handler) ? e.handler.bind(n) : t[e.handler];
      Ee(r) && Te(i, r, e);
    }
}
function vu(e) {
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
      const l = kf[s] || n && n[s];
      e[s] = l ? l(e[s], t[s]) : t[s];
    }
  return e;
}
const kf = {
  data: rl,
  props: sl,
  emits: sl,
  // objects
  methods: fo,
  computed: fo,
  // lifecycle
  beforeCreate: ft,
  created: ft,
  beforeMount: ft,
  mounted: ft,
  beforeUpdate: ft,
  updated: ft,
  beforeDestroy: ft,
  beforeUnmount: ft,
  destroyed: ft,
  unmounted: ft,
  activated: ft,
  deactivated: ft,
  errorCaptured: ft,
  serverPrefetch: ft,
  // assets
  components: fo,
  directives: fo,
  // watch
  watch: Mf,
  // provide / inject
  provide: rl,
  inject: Tf
};
function rl(e, t) {
  return t ? e ? function() {
    return at(
      Ee(e) ? e.call(this, this) : e,
      Ee(t) ? t.call(this, this) : t
    );
  } : t : e;
}
function Tf(e, t) {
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
function ft(e, t) {
  return e ? [...new Set([].concat(e, t))] : t;
}
function fo(e, t) {
  return e ? at(/* @__PURE__ */ Object.create(null), e, t) : t;
}
function sl(e, t) {
  return e ? _e(e) && _e(t) ? [.../* @__PURE__ */ new Set([...e, ...t])] : at(
    /* @__PURE__ */ Object.create(null),
    ol(e),
    ol(t ?? {})
  ) : t;
}
function Mf(e, t) {
  if (!e) return t;
  if (!t) return e;
  const n = at(/* @__PURE__ */ Object.create(null), e);
  for (const o in t)
    n[o] = ft(e[o], t[o]);
  return n;
}
function mu() {
  return {
    app: null,
    config: {
      isNativeTag: Ea,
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
let If = 0;
function $f(e, t) {
  return function(o, i = null) {
    Ee(o) || (o = at({}, o)), i != null && !Be(i) && (i = null);
    const r = mu(), s = /* @__PURE__ */ new WeakSet(), l = [];
    let a = !1;
    const u = r.app = {
      _uid: If++,
      _component: o,
      _props: i,
      _container: null,
      _context: r,
      _instance: null,
      version: ch,
      get config() {
        return r.config;
      },
      set config(c) {
      },
      use(c, ...f) {
        return s.has(c) || (c && Ee(c.install) ? (s.add(c), c.install(u, ...f)) : Ee(c) && (s.add(c), c(u, ...f))), u;
      },
      mixin(c) {
        return r.mixins.includes(c) || r.mixins.push(c), u;
      },
      component(c, f) {
        return f ? (r.components[c] = f, u) : r.components[c];
      },
      directive(c, f) {
        return f ? (r.directives[c] = f, u) : r.directives[c];
      },
      mount(c, f, g) {
        if (!a) {
          const y = u._ceVNode || Me(o, i);
          return y.appContext = r, g === !0 ? g = "svg" : g === !1 && (g = void 0), e(y, c, g), a = !0, u._container = c, c.__vue_app__ = u, nr(y.component);
        }
      },
      onUnmount(c) {
        l.push(c);
      },
      unmount() {
        a && (zt(
          l,
          u._instance,
          16
        ), e(null, u._container), delete u._container.__vue_app__);
      },
      provide(c, f) {
        return r.provides[c] = f, u;
      },
      runWithContext(c) {
        const f = Wn;
        Wn = u;
        try {
          return c();
        } finally {
          Wn = f;
        }
      }
    };
    return u;
  };
}
let Wn = null;
function In(e, t) {
  if (lt) {
    let n = lt.provides;
    const o = lt.parent && lt.parent.provides;
    o === n && (n = lt.provides = Object.create(o)), n[e] = t;
  }
}
function Vt(e, t, n = !1) {
  const o = vn();
  if (o || Wn) {
    let i = Wn ? Wn._context.provides : o ? o.parent == null || o.ce ? o.vnode.appContext && o.vnode.appContext.provides : o.parent.provides : void 0;
    if (i && e in i)
      return i[e];
    if (arguments.length > 1)
      return n && Ee(t) ? t.call(o && o.proxy) : t;
  }
}
const yu = {}, _u = () => Object.create(yu), wu = (e) => Object.getPrototypeOf(e) === yu;
function Pf(e, t, n, o = !1) {
  const i = {}, r = _u();
  e.propsDefaults = /* @__PURE__ */ Object.create(null), bu(e, t, i, r);
  for (const s in e.propsOptions[0])
    s in i || (i[s] = void 0);
  n ? e.props = o ? i : Wd(i) : e.type.props ? e.props = i : e.props = r, e.attrs = r;
}
function Af(e, t, n, o) {
  const {
    props: i,
    attrs: r,
    vnode: { patchFlag: s }
  } = e, l = Ae(i), [a] = e.propsOptions;
  let u = !1;
  if (
    // always force full diff in dev
    // - #1942 if hmr is enabled with sfc component
    // - vite#872 non-sfc component used by sfc component
    (o || s > 0) && !(s & 16)
  ) {
    if (s & 8) {
      const c = e.vnode.dynamicProps;
      for (let f = 0; f < c.length; f++) {
        let g = c[f];
        if (er(e.emitsOptions, g))
          continue;
        const y = t[g];
        if (a)
          if (De(r, g))
            y !== r[g] && (r[g] = y, u = !0);
          else {
            const k = xt(g);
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
          y !== r[g] && (r[g] = y, u = !0);
      }
    }
  } else {
    bu(e, t, i, r) && (u = !0);
    let c;
    for (const f in l)
      (!t || // for camelCase
      !De(t, f) && // it's possible the original props was passed in as kebab-case
      // and converted to camelCase (#955)
      ((c = Dn(f)) === f || !De(t, c))) && (a ? n && // for camelCase
      (n[f] !== void 0 || // for kebab-case
      n[c] !== void 0) && (i[f] = Fr(
        a,
        l,
        f,
        void 0,
        e,
        !0
      )) : delete i[f]);
    if (r !== l)
      for (const f in r)
        (!t || !De(t, f)) && (delete r[f], u = !0);
  }
  u && Xt(e.attrs, "set", "");
}
function bu(e, t, n, o) {
  const [i, r] = e.propsOptions;
  let s = !1, l;
  if (t)
    for (let a in t) {
      if (vo(a))
        continue;
      const u = t[a];
      let c;
      i && De(i, c = xt(a)) ? !r || !r.includes(c) ? n[c] = u : (l || (l = {}))[c] = u : er(e.emitsOptions, a) || (!(a in o) || u !== o[a]) && (o[a] = u, s = !0);
    }
  if (r) {
    const a = Ae(n), u = l || He;
    for (let c = 0; c < r.length; c++) {
      const f = r[c];
      n[f] = Fr(
        i,
        a,
        f,
        u[f],
        e,
        !De(u, f)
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
    ] && (o === "" || o === Dn(n)) && (o = !0));
  }
  return o;
}
const Df = /* @__PURE__ */ new WeakMap();
function xu(e, t, n = !1) {
  const o = n ? Df : t.propsCache, i = o.get(e);
  if (i)
    return i;
  const r = e.props, s = {}, l = [];
  let a = !1;
  if (!Ee(e)) {
    const c = (f) => {
      a = !0;
      const [g, y] = xu(f, t, !0);
      at(s, g), y && l.push(...y);
    };
    !n && t.mixins.length && t.mixins.forEach(c), e.extends && c(e.extends), e.mixins && e.mixins.forEach(c);
  }
  if (!r && !a)
    return Be(e) && o.set(e, Ln), Ln;
  if (_e(r))
    for (let c = 0; c < r.length; c++) {
      const f = xt(r[c]);
      ll(f) && (s[f] = He);
    }
  else if (r)
    for (const c in r) {
      const f = xt(c);
      if (ll(f)) {
        const g = r[c], y = s[f] = _e(g) || Ee(g) ? { type: g } : at({}, g), k = y.type;
        let E = !1, M = !0;
        if (_e(k))
          for (let $ = 0; $ < k.length; ++$) {
            const V = k[$], S = Ee(V) && V.name;
            if (S === "Boolean") {
              E = !0;
              break;
            } else S === "String" && (M = !1);
          }
        else
          E = Ee(k) && k.name === "Boolean";
        y[
          0
          /* shouldCast */
        ] = E, y[
          1
          /* shouldCastTrue */
        ] = M, (E || De(y, "default")) && l.push(f);
      }
    }
  const u = [s, l];
  return Be(e) && o.set(e, u), u;
}
function ll(e) {
  return e[0] !== "$" && !vo(e);
}
const bs = (e) => e === "_" || e === "_ctx" || e === "$stable", xs = (e) => _e(e) ? e.map(At) : [At(e)], Of = (e, t, n) => {
  if (t._n)
    return t;
  const o = yt((...i) => xs(t(...i)), n);
  return o._c = !1, o;
}, Su = (e, t, n) => {
  const o = e._ctx;
  for (const i in e) {
    if (bs(i)) continue;
    const r = e[i];
    if (Ee(r))
      t[i] = Of(i, r, o);
    else if (r != null) {
      const s = xs(r);
      t[i] = () => s;
    }
  }
}, Eu = (e, t) => {
  const n = xs(t);
  e.slots.default = () => n;
}, Cu = (e, t, n) => {
  for (const o in t)
    (n || !bs(o)) && (e[o] = t[o]);
}, Rf = (e, t, n) => {
  const o = e.slots = _u();
  if (e.vnode.shapeFlag & 32) {
    const i = t._;
    i ? (Cu(o, t, n), n && Ta(o, "_", i, !0)) : Su(t, o);
  } else t && Eu(e, t);
}, Vf = (e, t, n) => {
  const { vnode: o, slots: i } = e;
  let r = !0, s = He;
  if (o.shapeFlag & 32) {
    const l = t._;
    l ? n && l === 1 ? r = !1 : Cu(i, t, n) : (r = !t.$stable, Su(t, i)), s = t;
  } else t && (Eu(e, t), s = { default: 1 });
  if (r)
    for (const l in i)
      !bs(l) && s[l] == null && delete i[l];
}, ht = Jf;
function Bf(e) {
  return zf(e);
}
function zf(e, t) {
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
    parentNode: f,
    nextSibling: g,
    setScopeId: y = Rt,
    insertStaticContent: k
  } = e, E = (p, x, h, d = null, m = null, _ = null, b = void 0, O = null, B = !!x.dynamicChildren) => {
    if (p === x)
      return;
    p && !ao(p, x) && (d = de(p), le(p, m, _, !0), p = null), x.patchFlag === -2 && (B = !1, x.dynamicChildren = null);
    const { type: R, ref: U, shapeFlag: H } = x;
    switch (R) {
      case tr:
        M(p, x, h, d);
        break;
      case nn:
        $(p, x, h, d);
        break;
      case gi:
        p == null && V(x, h, d, b);
        break;
      case pe:
        P(
          p,
          x,
          h,
          d,
          m,
          _,
          b,
          O,
          B
        );
        break;
      default:
        H & 1 ? Y(
          p,
          x,
          h,
          d,
          m,
          _,
          b,
          O,
          B
        ) : H & 6 ? ce(
          p,
          x,
          h,
          d,
          m,
          _,
          b,
          O,
          B
        ) : (H & 64 || H & 128) && R.process(
          p,
          x,
          h,
          d,
          m,
          _,
          b,
          O,
          B,
          me
        );
    }
    U != null && m ? bo(U, p && p.ref, _, x || p, !x) : U == null && p && p.ref != null && bo(p.ref, null, _, p, !0);
  }, M = (p, x, h, d) => {
    if (p == null)
      o(
        x.el = l(x.children),
        h,
        d
      );
    else {
      const m = x.el = p.el;
      x.children !== p.children && u(m, x.children);
    }
  }, $ = (p, x, h, d) => {
    p == null ? o(
      x.el = a(x.children || ""),
      h,
      d
    ) : x.el = p.el;
  }, V = (p, x, h, d) => {
    [p.el, p.anchor] = k(
      p.children,
      x,
      h,
      d,
      p.el,
      p.anchor
    );
  }, S = ({ el: p, anchor: x }, h, d) => {
    let m;
    for (; p && p !== x; )
      m = g(p), o(p, h, d), p = m;
    o(x, h, d);
  }, N = ({ el: p, anchor: x }) => {
    let h;
    for (; p && p !== x; )
      h = g(p), i(p), p = h;
    i(x);
  }, Y = (p, x, h, d, m, _, b, O, B) => {
    if (x.type === "svg" ? b = "svg" : x.type === "math" && (b = "mathml"), p == null)
      Z(
        x,
        h,
        d,
        m,
        _,
        b,
        O,
        B
      );
    else {
      const R = p.el && p.el._isVueCE ? p.el : null;
      try {
        R && R._beginPatch(), oe(
          p,
          x,
          m,
          _,
          b,
          O,
          B
        );
      } finally {
        R && R._endPatch();
      }
    }
  }, Z = (p, x, h, d, m, _, b, O) => {
    let B, R;
    const { props: U, shapeFlag: H, transition: j, dirs: te } = p;
    if (B = p.el = s(
      p.type,
      _,
      U && U.is,
      U
    ), H & 8 ? c(B, p.children) : H & 16 && X(
      p.children,
      B,
      null,
      d,
      m,
      br(p, _),
      b,
      O
    ), te && wn(p, null, d, "created"), q(B, p, p.scopeId, b, d), U) {
      for (const be in U)
        be !== "value" && !vo(be) && r(B, be, null, U[be], _, d);
      "value" in U && r(B, "value", null, U.value, _), (R = U.onVnodeBeforeMount) && Mt(R, d, p);
    }
    te && wn(p, null, d, "beforeMount");
    const xe = Hf(m, j);
    xe && j.beforeEnter(B), o(B, x, h), ((R = U && U.onVnodeMounted) || xe || te) && ht(() => {
      R && Mt(R, d, p), xe && j.enter(B), te && wn(p, null, d, "mounted");
    }, m);
  }, q = (p, x, h, d, m) => {
    if (h && y(p, h), d)
      for (let _ = 0; _ < d.length; _++)
        y(p, d[_]);
    if (m) {
      let _ = m.subTree;
      if (x === _ || Iu(_.type) && (_.ssContent === x || _.ssFallback === x)) {
        const b = m.vnode;
        q(
          p,
          b,
          b.scopeId,
          b.slotScopeIds,
          m.parent
        );
      }
    }
  }, X = (p, x, h, d, m, _, b, O, B = 0) => {
    for (let R = B; R < p.length; R++) {
      const U = p[R] = O ? un(p[R]) : At(p[R]);
      E(
        null,
        U,
        x,
        h,
        d,
        m,
        _,
        b,
        O
      );
    }
  }, oe = (p, x, h, d, m, _, b) => {
    const O = x.el = p.el;
    let { patchFlag: B, dynamicChildren: R, dirs: U } = x;
    B |= p.patchFlag & 16;
    const H = p.props || He, j = x.props || He;
    let te;
    if (h && bn(h, !1), (te = j.onVnodeBeforeUpdate) && Mt(te, h, x, p), U && wn(x, p, h, "beforeUpdate"), h && bn(h, !0), (H.innerHTML && j.innerHTML == null || H.textContent && j.textContent == null) && c(O, ""), R ? J(
      p.dynamicChildren,
      R,
      O,
      h,
      d,
      br(x, m),
      _
    ) : b || F(
      p,
      x,
      O,
      null,
      h,
      d,
      br(x, m),
      _,
      !1
    ), B > 0) {
      if (B & 16)
        W(O, H, j, h, m);
      else if (B & 2 && H.class !== j.class && r(O, "class", null, j.class, m), B & 4 && r(O, "style", H.style, j.style, m), B & 8) {
        const xe = x.dynamicProps;
        for (let be = 0; be < xe.length; be++) {
          const $e = xe[be], Ze = H[$e], qe = j[$e];
          (qe !== Ze || $e === "value") && r(O, $e, Ze, qe, m, h);
        }
      }
      B & 1 && p.children !== x.children && c(O, x.children);
    } else !b && R == null && W(O, H, j, h, m);
    ((te = j.onVnodeUpdated) || U) && ht(() => {
      te && Mt(te, h, x, p), U && wn(x, p, h, "updated");
    }, d);
  }, J = (p, x, h, d, m, _, b) => {
    for (let O = 0; O < x.length; O++) {
      const B = p[O], R = x[O], U = (
        // oldVNode may be an errored async setup() component inside Suspense
        // which will not have a mounted element
        B.el && // - In the case of a Fragment, we need to provide the actual parent
        // of the Fragment itself so it can move its children.
        (B.type === pe || // - In the case of different nodes, there is going to be a replacement
        // which also requires the correct parent container
        !ao(B, R) || // - In the case of a component, it could contain anything.
        B.shapeFlag & 198) ? f(B.el) : (
          // In other cases, the parent container is not actually used so we
          // just pass the block element here to avoid a DOM parentNode call.
          h
        )
      );
      E(
        B,
        R,
        U,
        null,
        d,
        m,
        _,
        b,
        !0
      );
    }
  }, W = (p, x, h, d, m) => {
    if (x !== h) {
      if (x !== He)
        for (const _ in x)
          !vo(_) && !(_ in h) && r(
            p,
            _,
            x[_],
            null,
            m,
            d
          );
      for (const _ in h) {
        if (vo(_)) continue;
        const b = h[_], O = x[_];
        b !== O && _ !== "value" && r(p, _, O, b, m, d);
      }
      "value" in h && r(p, "value", x.value, h.value, m);
    }
  }, P = (p, x, h, d, m, _, b, O, B) => {
    const R = x.el = p ? p.el : l(""), U = x.anchor = p ? p.anchor : l("");
    let { patchFlag: H, dynamicChildren: j, slotScopeIds: te } = x;
    te && (O = O ? O.concat(te) : te), p == null ? (o(R, h, d), o(U, h, d), X(
      // #10007
      // such fragment like `<></>` will be compiled into
      // a fragment which doesn't have a children.
      // In this case fallback to an empty array
      x.children || [],
      h,
      U,
      m,
      _,
      b,
      O,
      B
    )) : H > 0 && H & 64 && j && // #2715 the previous fragment could've been a BAILed one as a result
    // of renderSlot() with no valid children
    p.dynamicChildren ? (J(
      p.dynamicChildren,
      j,
      h,
      m,
      _,
      b,
      O
    ), // #2080 if the stable fragment has a key, it's a <template v-for> that may
    //  get moved around. Make sure all root level vnodes inherit el.
    // #2134 or if it's a component root, it may also get moved around
    // as the component is being moved.
    (x.key != null || m && x === m.subTree) && Ss(
      p,
      x,
      !0
      /* shallow */
    )) : F(
      p,
      x,
      h,
      U,
      m,
      _,
      b,
      O,
      B
    );
  }, ce = (p, x, h, d, m, _, b, O, B) => {
    x.slotScopeIds = O, p == null ? x.shapeFlag & 512 ? m.ctx.activate(
      x,
      h,
      d,
      b,
      B
    ) : T(
      x,
      h,
      d,
      m,
      _,
      b,
      B
    ) : G(p, x, B);
  }, T = (p, x, h, d, m, _, b) => {
    const O = p.component = oh(
      p,
      d,
      m
    );
    if (su(p) && (O.ctx.renderer = me), ih(O, !1, b), O.asyncDep) {
      if (m && m.registerDep(O, A, b), !p.el) {
        const B = O.subTree = Me(nn);
        $(null, B, x, h), p.placeholder = B.el;
      }
    } else
      A(
        O,
        p,
        x,
        h,
        m,
        _,
        b
      );
  }, G = (p, x, h) => {
    const d = x.component = p.component;
    if (Zf(p, x, h))
      if (d.asyncDep && !d.asyncResolved) {
        L(d, x, h);
        return;
      } else
        d.next = x, d.update();
    else
      x.el = p.el, d.vnode = x;
  }, A = (p, x, h, d, m, _, b) => {
    const O = () => {
      if (p.isMounted) {
        let { next: H, bu: j, u: te, parent: xe, vnode: be } = p;
        {
          const ut = Nu(p);
          if (ut) {
            H && (H.el = be.el, L(p, H, b)), ut.asyncDep.then(() => {
              p.isUnmounted || O();
            });
            return;
          }
        }
        let $e = H, Ze;
        bn(p, !1), H ? (H.el = be.el, L(p, H, b)) : H = be, j && fi(j), (Ze = H.props && H.props.onVnodeBeforeUpdate) && Mt(Ze, xe, H, be), bn(p, !0);
        const qe = ul(p), vt = p.subTree;
        p.subTree = qe, E(
          vt,
          qe,
          // parent may have changed if it's in a teleport
          f(vt.el),
          // anchor may have changed if it's in a fragment
          de(vt),
          p,
          m,
          _
        ), H.el = qe.el, $e === null && qf(p, qe.el), te && ht(te, m), (Ze = H.props && H.props.onVnodeUpdated) && ht(
          () => Mt(Ze, xe, H, be),
          m
        );
      } else {
        let H;
        const { el: j, props: te } = x, { bm: xe, m: be, parent: $e, root: Ze, type: qe } = p, vt = Yn(x);
        bn(p, !1), xe && fi(xe), !vt && (H = te && te.onVnodeBeforeMount) && Mt(H, $e, x), bn(p, !0);
        {
          Ze.ce && // @ts-expect-error _def is private
          Ze.ce._def.shadowRoot !== !1 && Ze.ce._injectChildStyle(qe);
          const ut = p.subTree = ul(p);
          E(
            null,
            ut,
            h,
            d,
            p,
            m,
            _
          ), x.el = ut.el;
        }
        if (be && ht(be, m), !vt && (H = te && te.onVnodeMounted)) {
          const ut = x;
          ht(
            () => Mt(H, $e, ut),
            m
          );
        }
        (x.shapeFlag & 256 || $e && Yn($e.vnode) && $e.vnode.shapeFlag & 256) && p.a && ht(p.a, m), p.isMounted = !0, x = h = d = null;
      }
    };
    p.scope.on();
    const B = p.effect = new Da(O);
    p.scope.off();
    const R = p.update = B.run.bind(B), U = p.job = B.runIfDirty.bind(B);
    U.i = p, U.id = p.uid, B.scheduler = () => ys(U), bn(p, !0), R();
  }, L = (p, x, h) => {
    x.component = p;
    const d = p.vnode.props;
    p.vnode = x, p.next = null, Af(p, x.props, d, h), Vf(p, x.children, h), en(), qs(p), tn();
  }, F = (p, x, h, d, m, _, b, O, B = !1) => {
    const R = p && p.children, U = p ? p.shapeFlag : 0, H = x.children, { patchFlag: j, shapeFlag: te } = x;
    if (j > 0) {
      if (j & 128) {
        ee(
          R,
          H,
          h,
          d,
          m,
          _,
          b,
          O,
          B
        );
        return;
      } else if (j & 256) {
        Q(
          R,
          H,
          h,
          d,
          m,
          _,
          b,
          O,
          B
        );
        return;
      }
    }
    te & 8 ? (U & 16 && re(R, m, _), H !== R && c(h, H)) : U & 16 ? te & 16 ? ee(
      R,
      H,
      h,
      d,
      m,
      _,
      b,
      O,
      B
    ) : re(R, m, _, !0) : (U & 8 && c(h, ""), te & 16 && X(
      H,
      h,
      d,
      m,
      _,
      b,
      O,
      B
    ));
  }, Q = (p, x, h, d, m, _, b, O, B) => {
    p = p || Ln, x = x || Ln;
    const R = p.length, U = x.length, H = Math.min(R, U);
    let j;
    for (j = 0; j < H; j++) {
      const te = x[j] = B ? un(x[j]) : At(x[j]);
      E(
        p[j],
        te,
        h,
        null,
        m,
        _,
        b,
        O,
        B
      );
    }
    R > U ? re(
      p,
      m,
      _,
      !0,
      !1,
      H
    ) : X(
      x,
      h,
      d,
      m,
      _,
      b,
      O,
      B,
      H
    );
  }, ee = (p, x, h, d, m, _, b, O, B) => {
    let R = 0;
    const U = x.length;
    let H = p.length - 1, j = U - 1;
    for (; R <= H && R <= j; ) {
      const te = p[R], xe = x[R] = B ? un(x[R]) : At(x[R]);
      if (ao(te, xe))
        E(
          te,
          xe,
          h,
          null,
          m,
          _,
          b,
          O,
          B
        );
      else
        break;
      R++;
    }
    for (; R <= H && R <= j; ) {
      const te = p[H], xe = x[j] = B ? un(x[j]) : At(x[j]);
      if (ao(te, xe))
        E(
          te,
          xe,
          h,
          null,
          m,
          _,
          b,
          O,
          B
        );
      else
        break;
      H--, j--;
    }
    if (R > H) {
      if (R <= j) {
        const te = j + 1, xe = te < U ? x[te].el : d;
        for (; R <= j; )
          E(
            null,
            x[R] = B ? un(x[R]) : At(x[R]),
            h,
            xe,
            m,
            _,
            b,
            O,
            B
          ), R++;
      }
    } else if (R > j)
      for (; R <= H; )
        le(p[R], m, _, !0), R++;
    else {
      const te = R, xe = R, be = /* @__PURE__ */ new Map();
      for (R = xe; R <= j; R++) {
        const tt = x[R] = B ? un(x[R]) : At(x[R]);
        tt.key != null && be.set(tt.key, R);
      }
      let $e, Ze = 0;
      const qe = j - xe + 1;
      let vt = !1, ut = 0;
      const mn = new Array(qe);
      for (R = 0; R < qe; R++) mn[R] = 0;
      for (R = te; R <= H; R++) {
        const tt = p[R];
        if (Ze >= qe) {
          le(tt, m, _, !0);
          continue;
        }
        let Pe;
        if (tt.key != null)
          Pe = be.get(tt.key);
        else
          for ($e = xe; $e <= j; $e++)
            if (mn[$e - xe] === 0 && ao(tt, x[$e])) {
              Pe = $e;
              break;
            }
        Pe === void 0 ? le(tt, m, _, !0) : (mn[Pe - xe] = R + 1, Pe >= ut ? ut = Pe : vt = !0, E(
          tt,
          x[Pe],
          h,
          null,
          m,
          _,
          b,
          O,
          B
        ), Ze++);
      }
      const Zo = vt ? Lf(mn) : Ln;
      for ($e = Zo.length - 1, R = qe - 1; R >= 0; R--) {
        const tt = xe + R, Pe = x[tt], yn = x[tt + 1], ro = tt + 1 < U ? (
          // #13559, fallback to el placeholder for unresolved async component
          yn.el || yn.placeholder
        ) : d;
        mn[R] === 0 ? E(
          null,
          Pe,
          h,
          ro,
          m,
          _,
          b,
          O,
          B
        ) : vt && ($e < 0 || R !== Zo[$e] ? ie(Pe, h, ro, 2) : $e--);
      }
    }
  }, ie = (p, x, h, d, m = null) => {
    const { el: _, type: b, transition: O, children: B, shapeFlag: R } = p;
    if (R & 6) {
      ie(p.component.subTree, x, h, d);
      return;
    }
    if (R & 128) {
      p.suspense.move(x, h, d);
      return;
    }
    if (R & 64) {
      b.move(p, x, h, me);
      return;
    }
    if (b === pe) {
      o(_, x, h);
      for (let H = 0; H < B.length; H++)
        ie(B[H], x, h, d);
      o(p.anchor, x, h);
      return;
    }
    if (b === gi) {
      S(p, x, h);
      return;
    }
    if (d !== 2 && R & 1 && O)
      if (d === 0)
        O.beforeEnter(_), o(_, x, h), ht(() => O.enter(_), m);
      else {
        const { leave: H, delayLeave: j, afterLeave: te } = O, xe = () => {
          p.ctx.isUnmounted ? i(_) : o(_, x, h);
        }, be = () => {
          _._isLeaving && _[df](
            !0
            /* cancelled */
          ), H(_, () => {
            xe(), te && te();
          });
        };
        j ? j(_, xe, be) : be();
      }
    else
      o(_, x, h);
  }, le = (p, x, h, d = !1, m = !1) => {
    const {
      type: _,
      props: b,
      ref: O,
      children: B,
      dynamicChildren: R,
      shapeFlag: U,
      patchFlag: H,
      dirs: j,
      cacheIndex: te
    } = p;
    if (H === -2 && (m = !1), O != null && (en(), bo(O, null, h, p, !0), tn()), te != null && (x.renderCache[te] = void 0), U & 256) {
      x.ctx.deactivate(p);
      return;
    }
    const xe = U & 1 && j, be = !Yn(p);
    let $e;
    if (be && ($e = b && b.onVnodeBeforeUnmount) && Mt($e, x, p), U & 6)
      ae(p.component, h, d);
    else {
      if (U & 128) {
        p.suspense.unmount(h, d);
        return;
      }
      xe && wn(p, null, x, "beforeUnmount"), U & 64 ? p.type.remove(
        p,
        x,
        h,
        me,
        d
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
      ) : (_ === pe && H & 384 || !m && U & 16) && re(B, x, h), d && we(p);
    }
    (be && ($e = b && b.onVnodeUnmounted) || xe) && ht(() => {
      $e && Mt($e, x, p), xe && wn(p, null, x, "unmounted");
    }, h);
  }, we = (p) => {
    const { type: x, el: h, anchor: d, transition: m } = p;
    if (x === pe) {
      Se(h, d);
      return;
    }
    if (x === gi) {
      N(p);
      return;
    }
    const _ = () => {
      i(h), m && !m.persisted && m.afterLeave && m.afterLeave();
    };
    if (p.shapeFlag & 1 && m && !m.persisted) {
      const { leave: b, delayLeave: O } = m, B = () => b(h, _);
      O ? O(p.el, _, B) : B();
    } else
      _();
  }, Se = (p, x) => {
    let h;
    for (; p !== x; )
      h = g(p), i(p), p = h;
    i(x);
  }, ae = (p, x, h) => {
    const { bum: d, scope: m, job: _, subTree: b, um: O, m: B, a: R } = p;
    al(B), al(R), d && fi(d), m.stop(), _ && (_.flags |= 8, le(b, p, x, h)), O && ht(O, x), ht(() => {
      p.isUnmounted = !0;
    }, x);
  }, re = (p, x, h, d = !1, m = !1, _ = 0) => {
    for (let b = _; b < p.length; b++)
      le(p[b], x, h, d, m);
  }, de = (p) => {
    if (p.shapeFlag & 6)
      return de(p.component.subTree);
    if (p.shapeFlag & 128)
      return p.suspense.next();
    const x = g(p.anchor || p.el), h = x && x[nu];
    return h ? g(h) : x;
  };
  let Ne = !1;
  const Ie = (p, x, h) => {
    p == null ? x._vnode && le(x._vnode, null, null, !0) : E(
      x._vnode || null,
      p,
      x,
      null,
      null,
      null,
      h
    ), x._vnode = p, Ne || (Ne = !0, qs(), Qa(), Ne = !1);
  }, me = {
    p: E,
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
    render: Ie,
    hydrate: void 0,
    createApp: $f(Ie)
  };
}
function br({ type: e, props: t }, n) {
  return n === "svg" && e === "foreignObject" || n === "mathml" && e === "annotation-xml" && t && t.encoding && t.encoding.includes("html") ? void 0 : n;
}
function bn({ effect: e, job: t }, n) {
  n ? (e.flags |= 32, t.flags |= 4) : (e.flags &= -33, t.flags &= -5);
}
function Hf(e, t) {
  return (!e || e && !e.pendingBranch) && t && !t.persisted;
}
function Ss(e, t, n = !1) {
  const o = e.children, i = t.children;
  if (_e(o) && _e(i))
    for (let r = 0; r < o.length; r++) {
      const s = o[r];
      let l = i[r];
      l.shapeFlag & 1 && !l.dynamicChildren && ((l.patchFlag <= 0 || l.patchFlag === 32) && (l = i[r] = un(i[r]), l.el = s.el), !n && l.patchFlag !== -2 && Ss(s, l)), l.type === tr && // avoid cached text nodes retaining detached dom nodes
      l.patchFlag !== -1 && (l.el = s.el), l.type === nn && !l.el && (l.el = s.el);
    }
}
function Lf(e) {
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
function Nu(e) {
  const t = e.subTree.component;
  if (t)
    return t.asyncDep && !t.asyncResolved ? t : Nu(t);
}
function al(e) {
  if (e)
    for (let t = 0; t < e.length; t++)
      e[t].flags |= 8;
}
const Ff = /* @__PURE__ */ Symbol.for("v-scx"), Uf = () => Vt(Ff);
function Te(e, t, n) {
  return ku(e, t, n);
}
function ku(e, t, n = He) {
  const { immediate: o, deep: i, flush: r, once: s } = n, l = at({}, n), a = t && o || !t && r !== "post";
  let u;
  if ($o) {
    if (r === "sync") {
      const y = Uf();
      u = y.__watcherHandles || (y.__watcherHandles = []);
    } else if (!a) {
      const y = () => {
      };
      return y.stop = Rt, y.resume = Rt, y.pause = Rt, y;
    }
  }
  const c = lt;
  l.call = (y, k, E) => zt(y, c, k, E);
  let f = !1;
  r === "post" ? l.scheduler = (y) => {
    ht(y, c && c.suspense);
  } : r !== "sync" && (f = !0, l.scheduler = (y, k) => {
    k ? y() : ys(y);
  }), l.augmentJob = (y) => {
    t && (y.flags |= 4), f && (y.flags |= 2, c && (y.id = c.uid, y.i = c));
  };
  const g = of(e, t, l);
  return $o && (u ? u.push(g) : a && g()), g;
}
function Gf(e, t, n) {
  const o = this.proxy, i = Ye(e) ? e.includes(".") ? Tu(o, e) : () => o[e] : e.bind(o, o);
  let r;
  Ee(t) ? r = t : (r = t.handler, n = t);
  const s = Yo(this), l = ku(i, r.bind(o), n);
  return s(), l;
}
function Tu(e, t) {
  const n = t.split(".");
  return () => {
    let o = e;
    for (let i = 0; i < n.length && o; i++)
      o = o[n[i]];
    return o;
  };
}
const Yf = (e, t) => t === "modelValue" || t === "model-value" ? e.modelModifiers : e[`${t}Modifiers`] || e[`${xt(t)}Modifiers`] || e[`${Dn(t)}Modifiers`];
function Wf(e, t, ...n) {
  if (e.isUnmounted) return;
  const o = e.vnode.props || He;
  let i = n;
  const r = t.startsWith("update:"), s = r && Yf(o, t.slice(7));
  s && (s.trim && (i = n.map((c) => Ye(c) ? c.trim() : c)), s.number && (i = n.map(Wi)));
  let l, a = o[l = gr(t)] || // also try camelCase event handler (#2249)
  o[l = gr(xt(t))];
  !a && r && (a = o[l = gr(Dn(t))]), a && zt(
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
    e.emitted[l] = !0, zt(
      u,
      e,
      6,
      i
    );
  }
}
const Xf = /* @__PURE__ */ new WeakMap();
function Mu(e, t, n = !1) {
  const o = n ? Xf : t.emitsCache, i = o.get(e);
  if (i !== void 0)
    return i;
  const r = e.emits;
  let s = {}, l = !1;
  if (!Ee(e)) {
    const a = (u) => {
      const c = Mu(u, t, !0);
      c && (l = !0, at(s, c));
    };
    !n && t.mixins.length && t.mixins.forEach(a), e.extends && a(e.extends), e.mixins && e.mixins.forEach(a);
  }
  return !r && !l ? (Be(e) && o.set(e, null), null) : (_e(r) ? r.forEach((a) => s[a] = null) : at(s, r), Be(e) && o.set(e, s), s);
}
function er(e, t) {
  return !e || !Ui(t) ? !1 : (t = t.slice(2).replace(/Once$/, ""), De(e, t[0].toLowerCase() + t.slice(1)) || De(e, Dn(t)) || De(e, t));
}
function ul(e) {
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
    props: f,
    data: g,
    setupState: y,
    ctx: k,
    inheritAttrs: E
  } = e, M = Ti(e);
  let $, V;
  try {
    if (n.shapeFlag & 4) {
      const N = i || o, Y = N;
      $ = At(
        u.call(
          Y,
          N,
          c,
          f,
          y,
          g,
          k
        )
      ), V = l;
    } else {
      const N = t;
      $ = At(
        N.length > 1 ? N(
          f,
          { attrs: l, slots: s, emit: a }
        ) : N(
          f,
          null
        )
      ), V = t.props ? l : Kf(l);
    }
  } catch (N) {
    So.length = 0, qi(N, e, 1), $ = Me(nn);
  }
  let S = $;
  if (V && E !== !1) {
    const N = Object.keys(V), { shapeFlag: Y } = S;
    N.length && Y & 7 && (r && N.some(ls) && (V = jf(
      V,
      r
    )), S = qn(S, V, !1, !0));
  }
  return n.dirs && (S = qn(S, null, !1, !0), S.dirs = S.dirs ? S.dirs.concat(n.dirs) : n.dirs), n.transition && _s(S, n.transition), $ = S, Ti(M), $;
}
const Kf = (e) => {
  let t;
  for (const n in e)
    (n === "class" || n === "style" || Ui(n)) && ((t || (t = {}))[n] = e[n]);
  return t;
}, jf = (e, t) => {
  const n = {};
  for (const o in e)
    (!ls(o) || !(o.slice(9) in t)) && (n[o] = e[o]);
  return n;
};
function Zf(e, t, n) {
  const { props: o, children: i, component: r } = e, { props: s, children: l, patchFlag: a } = t, u = r.emitsOptions;
  if (t.dirs || t.transition)
    return !0;
  if (n && a >= 0) {
    if (a & 1024)
      return !0;
    if (a & 16)
      return o ? cl(o, s, u) : !!s;
    if (a & 8) {
      const c = t.dynamicProps;
      for (let f = 0; f < c.length; f++) {
        const g = c[f];
        if (s[g] !== o[g] && !er(u, g))
          return !0;
      }
    }
  } else
    return (i || l) && (!l || !l.$stable) ? !0 : o === s ? !1 : o ? s ? cl(o, s, u) : !0 : !!s;
  return !1;
}
function cl(e, t, n) {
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
function qf({ vnode: e, parent: t }, n) {
  for (; t; ) {
    const o = t.subTree;
    if (o.suspense && o.suspense.activeBranch === e && (o.el = e.el), o === e)
      (e = t.vnode).el = n, t = t.parent;
    else
      break;
  }
}
const Iu = (e) => e.__isSuspense;
function Jf(e, t) {
  t && t.pendingBranch ? _e(e) ? t.effects.push(...e) : t.effects.push(e) : lf(e);
}
const pe = /* @__PURE__ */ Symbol.for("v-fgt"), tr = /* @__PURE__ */ Symbol.for("v-txt"), nn = /* @__PURE__ */ Symbol.for("v-cmt"), gi = /* @__PURE__ */ Symbol.for("v-stc"), So = [];
let gt = null;
function D(e = !1) {
  So.push(gt = e ? null : []);
}
function Qf() {
  So.pop(), gt = So[So.length - 1] || null;
}
let Zn = 1;
function $i(e, t = !1) {
  Zn += e, e < 0 && gt && t && (gt.hasOnce = !0);
}
function $u(e) {
  return e.dynamicChildren = Zn > 0 ? gt || Ln : null, Qf(), Zn > 0 && gt && gt.push(e), e;
}
function z(e, t, n, o, i, r) {
  return $u(
    C(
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
  return $u(
    Me(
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
const Pu = ({ key: e }) => e ?? null, vi = ({
  ref: e,
  ref_key: t,
  ref_for: n
}) => (typeof e == "number" && (e = "" + e), e != null ? Ye(e) || Xe(e) || Ee(e) ? { i: ot, r: e, k: t, f: !!n } : e : null);
function C(e, t = null, n = null, o = 0, i = null, r = e === pe ? 0 : 1, s = !1, l = !1) {
  const a = {
    __v_isVNode: !0,
    __v_skip: !0,
    type: e,
    props: t,
    key: t && Pu(t),
    ref: t && vi(t),
    scopeId: tu,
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
    ctx: ot
  };
  return l ? (Es(a, n), r & 128 && e.normalize(a)) : n && (a.shapeFlag |= Ye(n) ? 8 : 16), Zn > 0 && // avoid a block node from tracking itself
  !s && // has current parent block
  gt && // presence of a patch flag indicates this node needs patching on updates.
  // component nodes also should always be patched, because even if the
  // component doesn't need to update, it needs to persist the instance on to
  // the next vnode so that it can be properly unmounted later.
  (a.patchFlag > 0 || r & 6) && // the EVENTS flag is only for hydration and if it is the only flag, the
  // vnode should not be considered dynamic due to handler caching.
  a.patchFlag !== 32 && gt.push(a), a;
}
const Me = eh;
function eh(e, t = null, n = null, o = 0, i = null, r = !1) {
  if ((!e || e === du) && (e = nn), Io(e)) {
    const l = qn(
      e,
      t,
      !0
      /* mergeRef: true */
    );
    return n && Es(l, n), Zn > 0 && !r && gt && (l.shapeFlag & 6 ? gt[gt.indexOf(e)] = l : gt.push(l)), l.patchFlag = -2, l;
  }
  if (ah(e) && (e = e.__vccOpts), t) {
    t = Ur(t);
    let { class: l, style: a } = t;
    l && !Ye(l) && (t.class = Qe(l)), Be(a) && (ms(a) && !_e(a) && (a = at({}, a)), t.style = it(a));
  }
  const s = Ye(e) ? 1 : Iu(e) ? 128 : af(e) ? 64 : Be(e) ? 4 : Ee(e) ? 2 : 0;
  return C(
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
  return e ? ms(e) || wu(e) ? at({}, e) : e : null;
}
function qn(e, t, n = !1, o = !1) {
  const { props: i, ref: r, patchFlag: s, children: l, transition: a } = e, u = t ? Cs(i || {}, t) : i, c = {
    __v_isVNode: !0,
    __v_skip: !0,
    type: e.type,
    props: u,
    key: u && Pu(u),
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
    ssContent: e.ssContent && qn(e.ssContent),
    ssFallback: e.ssFallback && qn(e.ssFallback),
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
function Re(e = " ", t = 0) {
  return Me(tr, null, e, t);
}
function dl(e, t) {
  const n = Me(gi, null, e);
  return n.staticCount = t, n;
}
function he(e = "", t = !1) {
  return t ? (D(), We(nn, null, e)) : Me(nn, null, e);
}
function At(e) {
  return e == null || typeof e == "boolean" ? Me(nn) : _e(e) ? Me(
    pe,
    null,
    // #3666, avoid reference pollution when reusing vnode
    e.slice()
  ) : Io(e) ? un(e) : Me(tr, null, String(e));
}
function un(e) {
  return e.el === null && e.patchFlag !== -1 || e.memo ? e : qn(e);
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
      !i && !wu(t) ? t._ctx = ot : i === 3 && ot && (ot.slots._ === 1 ? t._ = 1 : (t._ = 2, e.patchFlag |= 1024));
    }
  else Ee(t) ? (t = { default: t, _ctx: ot }, n = 32) : (t = String(t), o & 64 ? (n = 16, t = [Re(t)]) : n = 8);
  e.children = t, e.shapeFlag |= n;
}
function Cs(...e) {
  const t = {};
  for (let n = 0; n < e.length; n++) {
    const o = e[n];
    for (const i in o)
      if (i === "class")
        t.class !== o.class && (t.class = Qe([t.class, o.class]));
      else if (i === "style")
        t.style = it([t.style, o.style]);
      else if (Ui(i)) {
        const r = t[i], s = o[i];
        s && r !== s && !(_e(r) && r.includes(s)) && (t[i] = r ? [].concat(r, s) : s);
      } else i !== "" && (t[i] = o[i]);
  }
  return t;
}
function Mt(e, t, n, o = null) {
  zt(e, t, 7, [
    n,
    o
  ]);
}
const th = mu();
let nh = 0;
function oh(e, t, n) {
  const o = e.type, i = (t ? t.appContext : e.appContext) || th, r = {
    uid: nh++,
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
    scope: new Pa(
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
    propsOptions: xu(o, i),
    emitsOptions: Mu(o, i),
    // emit
    emit: null,
    // to be set immediately
    emitted: null,
    // props default value
    propsDefaults: He,
    // inheritAttrs
    inheritAttrs: o.inheritAttrs,
    // state
    ctx: He,
    data: He,
    props: He,
    attrs: He,
    slots: He,
    refs: He,
    setupState: He,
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
  return r.ctx = { _: r }, r.root = t ? t.root : r, r.emit = Wf.bind(null, r), e.ce && e.ce(r), r;
}
let lt = null;
const vn = () => lt || ot;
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
    (n) => lt = n
  ), Gr = t(
    "__VUE_SSR_SETTERS__",
    (n) => $o = n
  );
}
const Yo = (e) => {
  const t = lt;
  return Pi(e), e.scope.on(), () => {
    e.scope.off(), Pi(t);
  };
}, fl = () => {
  lt && lt.scope.off(), Pi(null);
};
function Au(e) {
  return e.vnode.shapeFlag & 4;
}
let $o = !1;
function ih(e, t = !1, n = !1) {
  t && Gr(t);
  const { props: o, children: i } = e.vnode, r = Au(e);
  Pf(e, o, r, t), Rf(e, i, n || t);
  const s = r ? rh(e, t) : void 0;
  return t && Gr(!1), s;
}
function rh(e, t) {
  const n = e.type;
  e.accessCache = /* @__PURE__ */ Object.create(null), e.proxy = new Proxy(e.ctx, bf);
  const { setup: o } = n;
  if (o) {
    en();
    const i = e.setupContext = o.length > 1 ? Ou(e) : null, r = Yo(e), s = Go(
      o,
      e,
      0,
      [
        e.props,
        i
      ]
    ), l = Ca(s);
    if (tn(), r(), (l || e.sp) && !Yn(e) && ru(e), l) {
      if (s.then(fl, fl), t)
        return s.then((a) => {
          hl(e, a);
        }).catch((a) => {
          qi(a, e, 0);
        });
      e.asyncDep = s;
    } else
      hl(e, s);
  } else
    Du(e);
}
function hl(e, t, n) {
  Ee(t) ? e.type.__ssrInlineRender ? e.ssrRender = t : e.render = t : Be(t) && (e.setupState = ja(t)), Du(e);
}
function Du(e, t, n) {
  const o = e.type;
  e.render || (e.render = o.render || Rt);
  {
    const i = Yo(e);
    en();
    try {
      Cf(e);
    } finally {
      tn(), i();
    }
  }
}
const sh = {
  get(e, t) {
    return st(e, "get", ""), e[t];
  }
};
function Ou(e) {
  const t = (n) => {
    e.exposed = n || {};
  };
  return {
    attrs: new Proxy(e.attrs, sh),
    slots: e.slots,
    emit: e.emit,
    expose: t
  };
}
function nr(e) {
  return e.exposed ? e.exposeProxy || (e.exposeProxy = new Proxy(ja(_o(e.exposed)), {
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
function lh(e, t = !0) {
  return Ee(e) ? e.displayName || e.name : e.name || t && e.__name;
}
function ah(e) {
  return Ee(e) && "__vccOpts" in e;
}
const ve = (e, t) => tf(e, t, $o);
function Oe(e, t, n) {
  try {
    $i(-1);
    const o = arguments.length;
    return o === 2 ? Be(t) && !_e(t) ? Io(t) ? Me(e, null, [t]) : Me(e, t) : Me(e, null, t) : (o > 3 ? n = Array.prototype.slice.call(arguments, 2) : o === 3 && Io(n) && (n = [n]), Me(e, t, n));
  } finally {
    $i(1);
  }
}
function uh(e, t) {
  const n = e.memo;
  if (n.length != t.length)
    return !1;
  for (let o = 0; o < n.length; o++)
    if (Jt(n[o], t[o]))
      return !1;
  return Zn > 0 && gt && gt.push(e), !0;
}
const ch = "3.5.24";
let Yr;
const pl = typeof window < "u" && window.trustedTypes;
if (pl)
  try {
    Yr = /* @__PURE__ */ pl.createPolicy("vue", {
      createHTML: (e) => e
    });
  } catch {
  }
const Ru = Yr ? (e) => Yr.createHTML(e) : (e) => e, dh = "http://www.w3.org/2000/svg", fh = "http://www.w3.org/1998/Math/MathML", Wt = typeof document < "u" ? document : null, gl = Wt && /* @__PURE__ */ Wt.createElement("template"), hh = {
  insert: (e, t, n) => {
    t.insertBefore(e, n || null);
  },
  remove: (e) => {
    const t = e.parentNode;
    t && t.removeChild(e);
  },
  createElement: (e, t, n, o) => {
    const i = t === "svg" ? Wt.createElementNS(dh, e) : t === "mathml" ? Wt.createElementNS(fh, e) : n ? Wt.createElement(e, { is: n }) : Wt.createElement(e);
    return e === "select" && o && o.multiple != null && i.setAttribute("multiple", o.multiple), i;
  },
  createText: (e) => Wt.createTextNode(e),
  createComment: (e) => Wt.createComment(e),
  setText: (e, t) => {
    e.nodeValue = t;
  },
  setElementText: (e, t) => {
    e.textContent = t;
  },
  parentNode: (e) => e.parentNode,
  nextSibling: (e) => e.nextSibling,
  querySelector: (e) => Wt.querySelector(e),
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
      gl.innerHTML = Ru(
        o === "svg" ? `<svg>${e}</svg>` : o === "mathml" ? `<math>${e}</math>` : e
      );
      const l = gl.content;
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
}, ph = /* @__PURE__ */ Symbol("_vtc");
function gh(e, t, n) {
  const o = e[ph];
  o && (t = (t ? [t, ...o] : [...o]).join(" ")), t == null ? e.removeAttribute("class") : n ? e.setAttribute("class", t) : e.className = t;
}
const vl = /* @__PURE__ */ Symbol("_vod"), vh = /* @__PURE__ */ Symbol("_vsh"), mh = /* @__PURE__ */ Symbol(""), yh = /(?:^|;)\s*display\s*:/;
function _h(e, t, n) {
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
      const s = o[mh];
      s && (n += ";" + s), o.cssText = n, r = yh.test(n);
    }
  } else t && e.removeAttribute("style");
  vl in e && (e[vl] = r ? o.display : "", e[vh] && (o.display = "none"));
}
const ml = /\s*!important$/;
function mi(e, t, n) {
  if (_e(n))
    n.forEach((o) => mi(e, t, o));
  else if (n == null && (n = ""), t.startsWith("--"))
    e.setProperty(t, n);
  else {
    const o = wh(e, t);
    ml.test(n) ? e.setProperty(
      Dn(o),
      n.replace(ml, ""),
      "important"
    ) : e[o] = n;
  }
}
const yl = ["Webkit", "Moz", "ms"], xr = {};
function wh(e, t) {
  const n = xr[t];
  if (n)
    return n;
  let o = xt(t);
  if (o !== "filter" && o in e)
    return xr[t] = o;
  o = Yi(o);
  for (let i = 0; i < yl.length; i++) {
    const r = yl[i] + o;
    if (r in e)
      return xr[t] = r;
  }
  return t;
}
const _l = "http://www.w3.org/1999/xlink";
function wl(e, t, n, o, i, r = Cd(t)) {
  o && t.startsWith("xlink:") ? n == null ? e.removeAttributeNS(_l, t.slice(6, t.length)) : e.setAttributeNS(_l, t, n) : n == null || r && !Ma(n) ? e.removeAttribute(t) : e.setAttribute(
    t,
    r ? "" : Nt(n) ? String(n) : n
  );
}
function bl(e, t, n, o, i) {
  if (t === "innerHTML" || t === "textContent") {
    n != null && (e[t] = t === "innerHTML" ? Ru(n) : n);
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
    l === "boolean" ? n = Ma(n) : n == null && l === "string" ? (n = "", s = !0) : l === "number" && (n = 0, s = !0);
  }
  try {
    e[t] = n;
  } catch {
  }
  s && e.removeAttribute(i || t);
}
function dn(e, t, n, o) {
  e.addEventListener(t, n, o);
}
function bh(e, t, n, o) {
  e.removeEventListener(t, n, o);
}
const xl = /* @__PURE__ */ Symbol("_vei");
function xh(e, t, n, o, i = null) {
  const r = e[xl] || (e[xl] = {}), s = r[t];
  if (o && s)
    s.value = o;
  else {
    const [l, a] = Sh(t);
    if (o) {
      const u = r[t] = Nh(
        o,
        i
      );
      dn(e, l, u, a);
    } else s && (bh(e, l, s, a), r[t] = void 0);
  }
}
const Sl = /(?:Once|Passive|Capture)$/;
function Sh(e) {
  let t;
  if (Sl.test(e)) {
    t = {};
    let o;
    for (; o = e.match(Sl); )
      e = e.slice(0, e.length - o[0].length), t[o[0].toLowerCase()] = !0;
  }
  return [e[2] === ":" ? e.slice(3) : Dn(e.slice(2)), t];
}
let Sr = 0;
const Eh = /* @__PURE__ */ Promise.resolve(), Ch = () => Sr || (Eh.then(() => Sr = 0), Sr = Date.now());
function Nh(e, t) {
  const n = (o) => {
    if (!o._vts)
      o._vts = Date.now();
    else if (o._vts <= n.attached)
      return;
    zt(
      kh(o, n.value),
      t,
      5,
      [o]
    );
  };
  return n.value = e, n.attached = Ch(), n;
}
function kh(e, t) {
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
const El = (e) => e.charCodeAt(0) === 111 && e.charCodeAt(1) === 110 && // lowercase letter
e.charCodeAt(2) > 96 && e.charCodeAt(2) < 123, Th = (e, t, n, o, i, r) => {
  const s = i === "svg";
  t === "class" ? gh(e, o, s) : t === "style" ? _h(e, n, o) : Ui(t) ? ls(t) || xh(e, t, n, o, r) : (t[0] === "." ? (t = t.slice(1), !0) : t[0] === "^" ? (t = t.slice(1), !1) : Mh(e, t, o, s)) ? (bl(e, t, o), !e.tagName.includes("-") && (t === "value" || t === "checked" || t === "selected") && wl(e, t, o, s, r, t !== "value")) : /* #11081 force set props for possible async custom element */ e._isVueCE && (/[A-Z]/.test(t) || !Ye(o)) ? bl(e, xt(t), o, r, t) : (t === "true-value" ? e._trueValue = o : t === "false-value" && (e._falseValue = o), wl(e, t, o, s));
};
function Mh(e, t, n, o) {
  if (o)
    return !!(t === "innerHTML" || t === "textContent" || t in e && El(t) && Ee(n));
  if (t === "spellcheck" || t === "draggable" || t === "translate" || t === "autocorrect" || t === "sandbox" && e.tagName === "IFRAME" || t === "form" || t === "list" && e.tagName === "INPUT" || t === "type" && e.tagName === "TEXTAREA")
    return !1;
  if (t === "width" || t === "height") {
    const i = e.tagName;
    if (i === "IMG" || i === "VIDEO" || i === "CANVAS" || i === "SOURCE")
      return !1;
  }
  return El(t) && Ye(n) ? !1 : t in e;
}
const Jn = (e) => {
  const t = e.props["onUpdate:modelValue"] || !1;
  return _e(t) ? (n) => fi(t, n) : t;
};
function Ih(e) {
  e.target.composing = !0;
}
function Cl(e) {
  const t = e.target;
  t.composing && (t.composing = !1, t.dispatchEvent(new Event("input")));
}
const Qt = /* @__PURE__ */ Symbol("_assign");
function Nl(e, t, n) {
  return t && (e = e.trim()), n && (e = Wi(e)), e;
}
const It = {
  created(e, { modifiers: { lazy: t, trim: n, number: o } }, i) {
    e[Qt] = Jn(i);
    const r = o || i.props && i.props.type === "number";
    dn(e, t ? "change" : "input", (s) => {
      s.target.composing || e[Qt](Nl(e.value, n, r));
    }), (n || r) && dn(e, "change", () => {
      e.value = Nl(e.value, n, r);
    }), t || (dn(e, "compositionstart", Ih), dn(e, "compositionend", Cl), dn(e, "change", Cl));
  },
  // set value on mounted so it's after min/max for type="range"
  mounted(e, { value: t }) {
    e.value = t ?? "";
  },
  beforeUpdate(e, { value: t, oldValue: n, modifiers: { lazy: o, trim: i, number: r } }, s) {
    if (e[Qt] = Jn(s), e.composing) return;
    const l = (r || e.type === "number") && !/^0\d/.test(e.value) ? Wi(e.value) : e.value, a = t ?? "";
    l !== a && (document.activeElement === e && e.type !== "range" && (o && t === n || i && e.value.trim() === a) || (e.value = a));
  }
}, kl = {
  // #4096 array checkboxes need to be deep traversed
  deep: !0,
  created(e, t, n) {
    e[Qt] = Jn(n), dn(e, "change", () => {
      const o = e._modelValue, i = Po(e), r = e.checked, s = e[Qt];
      if (_e(o)) {
        const l = cs(o, i), a = l !== -1;
        if (r && !a)
          s(o.concat(i));
        else if (!r && a) {
          const u = [...o];
          u.splice(l, 1), s(u);
        }
      } else if (io(o)) {
        const l = new Set(o);
        r ? l.add(i) : l.delete(i), s(l);
      } else
        s(Vu(e, r));
    });
  },
  // set initial checked on mount to wait for true-value/false-value
  mounted: Tl,
  beforeUpdate(e, t, n) {
    e[Qt] = Jn(n), Tl(e, t, n);
  }
};
function Tl(e, { value: t, oldValue: n }, o) {
  e._modelValue = t;
  let i;
  if (_e(t))
    i = cs(t, o.props.value) > -1;
  else if (io(t))
    i = t.has(o.props.value);
  else {
    if (t === n) return;
    i = Uo(t, Vu(e, !0));
  }
  e.checked !== i && (e.checked = i);
}
const xn = {
  // <select multiple> value need to be deep traversed
  deep: !0,
  created(e, { value: t, modifiers: { number: n } }, o) {
    const i = io(t);
    dn(e, "change", () => {
      const r = Array.prototype.filter.call(e.options, (s) => s.selected).map(
        (s) => n ? Wi(Po(s)) : Po(s)
      );
      e[Qt](
        e.multiple ? i ? new Set(r) : r : r[0]
      ), e._assigning = !0, bt(() => {
        e._assigning = !1;
      });
    }), e[Qt] = Jn(o);
  },
  // set value in mounted & updated because <select> relies on its children
  // <option>s.
  mounted(e, { value: t }) {
    Ml(e, t);
  },
  beforeUpdate(e, t, n) {
    e[Qt] = Jn(n);
  },
  updated(e, { value: t }) {
    e._assigning || Ml(e, t);
  }
};
function Ml(e, t) {
  const n = e.multiple, o = _e(t);
  if (!(n && !o && !io(t))) {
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
function Vu(e, t) {
  const n = t ? "_trueValue" : "_falseValue";
  return n in e ? e[n] : t;
}
const $h = ["ctrl", "shift", "alt", "meta"], Ph = {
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
  exact: (e, t) => $h.some((n) => e[`${n}Key`] && !t.includes(n))
}, Ah = (e, t) => {
  const n = e._withMods || (e._withMods = {}), o = t.join(".");
  return n[o] || (n[o] = ((i, ...r) => {
    for (let s = 0; s < t.length; s++) {
      const l = Ph[t[s]];
      if (l && l(i, t)) return;
    }
    return e(i, ...r);
  }));
}, Dh = /* @__PURE__ */ at({ patchProp: Th }, hh);
let Il;
function Oh() {
  return Il || (Il = Bf(Dh));
}
const Rh = ((...e) => {
  const t = Oh().createApp(...e), { mount: n } = t;
  return t.mount = (o) => {
    const i = Bh(o);
    if (!i) return;
    const r = t._component;
    !Ee(r) && !r.render && !r.template && (r.template = i.innerHTML), i.nodeType === 1 && (i.textContent = "");
    const s = n(i, !1, Vh(i));
    return i instanceof Element && (i.removeAttribute("v-cloak"), i.setAttribute("data-v-app", "")), s;
  }, t;
});
function Vh(e) {
  if (e instanceof SVGElement)
    return "svg";
  if (typeof MathMLElement == "function" && e instanceof MathMLElement)
    return "mathml";
}
function Bh(e) {
  return Ye(e) ? document.querySelector(e) : e;
}
function Ao(e) {
  return ds() ? (hi(e), !0) : !1;
}
function jt(e) {
  return typeof e == "function" ? e() : se(e);
}
const zh = typeof window < "u" && typeof document < "u", Hh = (e) => typeof e < "u", Lh = Object.prototype.toString, Fh = (e) => Lh.call(e) === "[object Object]", Uh = () => {
};
function Gh(e, t) {
  function n(...o) {
    return new Promise((i, r) => {
      Promise.resolve(e(() => t.apply(this, o), { fn: t, thisArg: this, args: o })).then(i).catch(r);
    });
  }
  return n;
}
const Bu = (e) => e();
function Yh(e = Bu) {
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
function $l(e, t = !1, n = "Timeout") {
  return new Promise((o, i) => {
    setTimeout(t ? () => i(n) : o, e);
  });
}
function Wh(e, t, n = {}) {
  const {
    eventFilter: o = Bu,
    ...i
  } = n;
  return Te(
    e,
    Gh(
      o,
      t
    ),
    i
  );
}
function Vn(e, t, n = {}) {
  const {
    eventFilter: o,
    ...i
  } = n, { eventFilter: r, pause: s, resume: l, isActive: a } = Yh(o);
  return { stop: Wh(
    e,
    t,
    {
      ...i,
      eventFilter: r
    }
  ), pause: s, resume: l, isActive: a };
}
function Xh(e, t = {}) {
  if (!Xe(e))
    return qd(e);
  const n = Array.isArray(e.value) ? Array.from({ length: e.value.length }) : {};
  for (const o in e.value)
    n[o] = Zd(() => ({
      get() {
        return e.value[o];
      },
      set(i) {
        var r;
        if ((r = jt(t.replaceRef)) != null ? r : !0)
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
  function n(f, { flush: g = "sync", deep: y = !1, timeout: k, throwOnTimeout: E } = {}) {
    let M = null;
    const V = [new Promise((S) => {
      M = Te(
        e,
        (N) => {
          f(N) !== t && (M?.(), S(N));
        },
        {
          flush: g,
          deep: y,
          immediate: !0
        }
      );
    })];
    return k != null && V.push(
      $l(k, E).then(() => jt(e)).finally(() => M?.())
    ), Promise.race(V);
  }
  function o(f, g) {
    if (!Xe(f))
      return n((N) => N === f, g);
    const { flush: y = "sync", deep: k = !1, timeout: E, throwOnTimeout: M } = g ?? {};
    let $ = null;
    const S = [new Promise((N) => {
      $ = Te(
        [e, f],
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
    return E != null && S.push(
      $l(E, M).then(() => jt(e)).finally(() => ($?.(), jt(e)))
    ), Promise.race(S);
  }
  function i(f) {
    return n((g) => !!g, f);
  }
  function r(f) {
    return o(null, f);
  }
  function s(f) {
    return o(void 0, f);
  }
  function l(f) {
    return n(Number.isNaN, f);
  }
  function a(f, g) {
    return n((y) => {
      const k = Array.from(y);
      return k.includes(f) || k.includes(jt(f));
    }, g);
  }
  function u(f) {
    return c(1, f);
  }
  function c(f = 1, g) {
    let y = -1;
    return n(() => (y += 1, y >= f), g);
  }
  return Array.isArray(jt(e)) ? {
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
function Kh(e) {
  var t;
  const n = jt(e);
  return (t = n?.$el) != null ? t : n;
}
const zu = zh ? window : void 0;
function Hu(...e) {
  let t, n, o, i;
  if (typeof e[0] == "string" || Array.isArray(e[0]) ? ([n, o, i] = e, t = zu) : [t, n, o, i] = e, !t)
    return Uh;
  Array.isArray(n) || (n = [n]), Array.isArray(o) || (o = [o]);
  const r = [], s = () => {
    r.forEach((c) => c()), r.length = 0;
  }, l = (c, f, g, y) => (c.addEventListener(f, g, y), () => c.removeEventListener(f, g, y)), a = Te(
    () => [Kh(t), jt(i)],
    ([c, f]) => {
      if (s(), !c)
        return;
      const g = Fh(f) ? { ...f } : f;
      r.push(
        ...n.flatMap((y) => o.map((k) => l(c, y, k, g)))
      );
    },
    { immediate: !0, flush: "post" }
  ), u = () => {
    a(), s();
  };
  return Ao(u), u;
}
function jh(e) {
  return typeof e == "function" ? e : typeof e == "string" ? (t) => t.key === e : Array.isArray(e) ? (t) => e.includes(t.key) : () => !0;
}
function Pl(...e) {
  let t, n, o = {};
  e.length === 3 ? (t = e[0], n = e[1], o = e[2]) : e.length === 2 ? typeof e[1] == "object" ? (t = !0, n = e[0], o = e[1]) : (t = e[0], n = e[1]) : (t = !0, n = e[0]);
  const {
    target: i = zu,
    eventName: r = "keydown",
    passive: s = !1,
    dedupe: l = !1
  } = o, a = jh(t);
  return Hu(i, r, (c) => {
    c.repeat && jt(l) || a(c) && n(c);
  }, s);
}
function Zh(e) {
  return JSON.parse(JSON.stringify(e));
}
function Er(e, t, n, o = {}) {
  var i, r, s;
  const {
    clone: l = !1,
    passive: a = !1,
    eventName: u,
    deep: c = !1,
    defaultValue: f,
    shouldEmit: g
  } = o, y = vn(), k = n || y?.emit || ((i = y?.$emit) == null ? void 0 : i.bind(y)) || ((s = (r = y?.proxy) == null ? void 0 : r.$emit) == null ? void 0 : s.bind(y?.proxy));
  let E = u;
  t || (t = "modelValue"), E = E || `update:${t.toString()}`;
  const M = (S) => l ? typeof l == "function" ? l(S) : Zh(S) : S, $ = () => Hh(e[t]) ? M(e[t]) : f, V = (S) => {
    g ? g(S) && k(E, S) : k(E, S);
  };
  if (a) {
    const S = $(), N = ye(S);
    let Y = !1;
    return Te(
      () => e[t],
      (Z) => {
        Y || (Y = !0, N.value = M(Z), bt(() => Y = !1));
      }
    ), Te(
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
var qh = { value: () => {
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
function Jh(e, t) {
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
    var n = this._, o = Jh(e + "", n), i, r = -1, s = o.length;
    if (arguments.length < 2) {
      for (; ++r < s; )
        if ((i = (e = o[r]).type) && (i = Qh(n[i], e.name)))
          return i;
      return;
    }
    if (t != null && typeof t != "function")
      throw new Error("invalid callback: " + t);
    for (; ++r < s; )
      if (i = (e = o[r]).type)
        n[i] = Al(n[i], e.name, t);
      else if (t == null)
        for (i in n)
          n[i] = Al(n[i], e.name, null);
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
function Qh(e, t) {
  for (var n = 0, o = e.length, i; n < o; ++n)
    if ((i = e[n]).name === t)
      return i.value;
}
function Al(e, t, n) {
  for (var o = 0, i = e.length; o < i; ++o)
    if (e[o].name === t) {
      e[o] = qh, e = e.slice(0, o).concat(e.slice(o + 1));
      break;
    }
  return n != null && e.push({ name: t, value: n }), e;
}
var Kr = "http://www.w3.org/1999/xhtml";
const Dl = {
  svg: "http://www.w3.org/2000/svg",
  xhtml: Kr,
  xlink: "http://www.w3.org/1999/xlink",
  xml: "http://www.w3.org/XML/1998/namespace",
  xmlns: "http://www.w3.org/2000/xmlns/"
};
function ir(e) {
  var t = e += "", n = t.indexOf(":");
  return n >= 0 && (t = e.slice(0, n)) !== "xmlns" && (e = e.slice(n + 1)), Dl.hasOwnProperty(t) ? { space: Dl[t], local: e } : e;
}
function ep(e) {
  return function() {
    var t = this.ownerDocument, n = this.namespaceURI;
    return n === Kr && t.documentElement.namespaceURI === Kr ? t.createElement(e) : t.createElementNS(n, e);
  };
}
function tp(e) {
  return function() {
    return this.ownerDocument.createElementNS(e.space, e.local);
  };
}
function Lu(e) {
  var t = ir(e);
  return (t.local ? tp : ep)(t);
}
function np() {
}
function Ns(e) {
  return e == null ? np : function() {
    return this.querySelector(e);
  };
}
function op(e) {
  typeof e != "function" && (e = Ns(e));
  for (var t = this._groups, n = t.length, o = new Array(n), i = 0; i < n; ++i)
    for (var r = t[i], s = r.length, l = o[i] = new Array(s), a, u, c = 0; c < s; ++c)
      (a = r[c]) && (u = e.call(a, a.__data__, c, r)) && ("__data__" in a && (u.__data__ = a.__data__), l[c] = u);
  return new _t(o, this._parents);
}
function ip(e) {
  return e == null ? [] : Array.isArray(e) ? e : Array.from(e);
}
function rp() {
  return [];
}
function Fu(e) {
  return e == null ? rp : function() {
    return this.querySelectorAll(e);
  };
}
function sp(e) {
  return function() {
    return ip(e.apply(this, arguments));
  };
}
function lp(e) {
  typeof e == "function" ? e = sp(e) : e = Fu(e);
  for (var t = this._groups, n = t.length, o = [], i = [], r = 0; r < n; ++r)
    for (var s = t[r], l = s.length, a, u = 0; u < l; ++u)
      (a = s[u]) && (o.push(e.call(a, a.__data__, u, s)), i.push(a));
  return new _t(o, i);
}
function Uu(e) {
  return function() {
    return this.matches(e);
  };
}
function Gu(e) {
  return function(t) {
    return t.matches(e);
  };
}
var ap = Array.prototype.find;
function up(e) {
  return function() {
    return ap.call(this.children, e);
  };
}
function cp() {
  return this.firstElementChild;
}
function dp(e) {
  return this.select(e == null ? cp : up(typeof e == "function" ? e : Gu(e)));
}
var fp = Array.prototype.filter;
function hp() {
  return Array.from(this.children);
}
function pp(e) {
  return function() {
    return fp.call(this.children, e);
  };
}
function gp(e) {
  return this.selectAll(e == null ? hp : pp(typeof e == "function" ? e : Gu(e)));
}
function vp(e) {
  typeof e != "function" && (e = Uu(e));
  for (var t = this._groups, n = t.length, o = new Array(n), i = 0; i < n; ++i)
    for (var r = t[i], s = r.length, l = o[i] = [], a, u = 0; u < s; ++u)
      (a = r[u]) && e.call(a, a.__data__, u, r) && l.push(a);
  return new _t(o, this._parents);
}
function Yu(e) {
  return new Array(e.length);
}
function mp() {
  return new _t(this._enter || this._groups.map(Yu), this._parents);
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
function yp(e) {
  return function() {
    return e;
  };
}
function _p(e, t, n, o, i, r) {
  for (var s = 0, l, a = t.length, u = r.length; s < u; ++s)
    (l = t[s]) ? (l.__data__ = r[s], o[s] = l) : n[s] = new Ai(e, r[s]);
  for (; s < a; ++s)
    (l = t[s]) && (i[s] = l);
}
function wp(e, t, n, o, i, r, s) {
  var l, a, u = /* @__PURE__ */ new Map(), c = t.length, f = r.length, g = new Array(c), y;
  for (l = 0; l < c; ++l)
    (a = t[l]) && (g[l] = y = s.call(a, a.__data__, l, t) + "", u.has(y) ? i[l] = a : u.set(y, a));
  for (l = 0; l < f; ++l)
    y = s.call(e, r[l], l, r) + "", (a = u.get(y)) ? (o[l] = a, a.__data__ = r[l], u.delete(y)) : n[l] = new Ai(e, r[l]);
  for (l = 0; l < c; ++l)
    (a = t[l]) && u.get(g[l]) === a && (i[l] = a);
}
function bp(e) {
  return e.__data__;
}
function xp(e, t) {
  if (!arguments.length)
    return Array.from(this, bp);
  var n = t ? wp : _p, o = this._parents, i = this._groups;
  typeof e != "function" && (e = yp(e));
  for (var r = i.length, s = new Array(r), l = new Array(r), a = new Array(r), u = 0; u < r; ++u) {
    var c = o[u], f = i[u], g = f.length, y = Sp(e.call(c, c && c.__data__, u, o)), k = y.length, E = l[u] = new Array(k), M = s[u] = new Array(k), $ = a[u] = new Array(g);
    n(c, f, E, M, $, y, t);
    for (var V = 0, S = 0, N, Y; V < k; ++V)
      if (N = E[V]) {
        for (V >= S && (S = V + 1); !(Y = M[S]) && ++S < k; )
          ;
        N._next = Y || null;
      }
  }
  return s = new _t(s, o), s._enter = l, s._exit = a, s;
}
function Sp(e) {
  return typeof e == "object" && "length" in e ? e : Array.from(e);
}
function Ep() {
  return new _t(this._exit || this._groups.map(Yu), this._parents);
}
function Cp(e, t, n) {
  var o = this.enter(), i = this, r = this.exit();
  return typeof e == "function" ? (o = e(o), o && (o = o.selection())) : o = o.append(e + ""), t != null && (i = t(i), i && (i = i.selection())), n == null ? r.remove() : n(r), o && i ? o.merge(i).order() : i;
}
function Np(e) {
  for (var t = e.selection ? e.selection() : e, n = this._groups, o = t._groups, i = n.length, r = o.length, s = Math.min(i, r), l = new Array(i), a = 0; a < s; ++a)
    for (var u = n[a], c = o[a], f = u.length, g = l[a] = new Array(f), y, k = 0; k < f; ++k)
      (y = u[k] || c[k]) && (g[k] = y);
  for (; a < i; ++a)
    l[a] = n[a];
  return new _t(l, this._parents);
}
function kp() {
  for (var e = this._groups, t = -1, n = e.length; ++t < n; )
    for (var o = e[t], i = o.length - 1, r = o[i], s; --i >= 0; )
      (s = o[i]) && (r && s.compareDocumentPosition(r) ^ 4 && r.parentNode.insertBefore(s, r), r = s);
  return this;
}
function Tp(e) {
  e || (e = Mp);
  function t(f, g) {
    return f && g ? e(f.__data__, g.__data__) : !f - !g;
  }
  for (var n = this._groups, o = n.length, i = new Array(o), r = 0; r < o; ++r) {
    for (var s = n[r], l = s.length, a = i[r] = new Array(l), u, c = 0; c < l; ++c)
      (u = s[c]) && (a[c] = u);
    a.sort(t);
  }
  return new _t(i, this._parents).order();
}
function Mp(e, t) {
  return e < t ? -1 : e > t ? 1 : e >= t ? 0 : NaN;
}
function Ip() {
  var e = arguments[0];
  return arguments[0] = this, e.apply(null, arguments), this;
}
function $p() {
  return Array.from(this);
}
function Pp() {
  for (var e = this._groups, t = 0, n = e.length; t < n; ++t)
    for (var o = e[t], i = 0, r = o.length; i < r; ++i) {
      var s = o[i];
      if (s)
        return s;
    }
  return null;
}
function Ap() {
  let e = 0;
  for (const t of this)
    ++e;
  return e;
}
function Dp() {
  return !this.node();
}
function Op(e) {
  for (var t = this._groups, n = 0, o = t.length; n < o; ++n)
    for (var i = t[n], r = 0, s = i.length, l; r < s; ++r)
      (l = i[r]) && e.call(l, l.__data__, r, i);
  return this;
}
function Rp(e) {
  return function() {
    this.removeAttribute(e);
  };
}
function Vp(e) {
  return function() {
    this.removeAttributeNS(e.space, e.local);
  };
}
function Bp(e, t) {
  return function() {
    this.setAttribute(e, t);
  };
}
function zp(e, t) {
  return function() {
    this.setAttributeNS(e.space, e.local, t);
  };
}
function Hp(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    n == null ? this.removeAttribute(e) : this.setAttribute(e, n);
  };
}
function Lp(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    n == null ? this.removeAttributeNS(e.space, e.local) : this.setAttributeNS(e.space, e.local, n);
  };
}
function Fp(e, t) {
  var n = ir(e);
  if (arguments.length < 2) {
    var o = this.node();
    return n.local ? o.getAttributeNS(n.space, n.local) : o.getAttribute(n);
  }
  return this.each((t == null ? n.local ? Vp : Rp : typeof t == "function" ? n.local ? Lp : Hp : n.local ? zp : Bp)(n, t));
}
function Wu(e) {
  return e.ownerDocument && e.ownerDocument.defaultView || e.document && e || e.defaultView;
}
function Up(e) {
  return function() {
    this.style.removeProperty(e);
  };
}
function Gp(e, t, n) {
  return function() {
    this.style.setProperty(e, t, n);
  };
}
function Yp(e, t, n) {
  return function() {
    var o = t.apply(this, arguments);
    o == null ? this.style.removeProperty(e) : this.style.setProperty(e, o, n);
  };
}
function Wp(e, t, n) {
  return arguments.length > 1 ? this.each((t == null ? Up : typeof t == "function" ? Yp : Gp)(e, t, n ?? "")) : Qn(this.node(), e);
}
function Qn(e, t) {
  return e.style.getPropertyValue(t) || Wu(e).getComputedStyle(e, null).getPropertyValue(t);
}
function Xp(e) {
  return function() {
    delete this[e];
  };
}
function Kp(e, t) {
  return function() {
    this[e] = t;
  };
}
function jp(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    n == null ? delete this[e] : this[e] = n;
  };
}
function Zp(e, t) {
  return arguments.length > 1 ? this.each((t == null ? Xp : typeof t == "function" ? jp : Kp)(e, t)) : this.node()[e];
}
function Xu(e) {
  return e.trim().split(/^|\s+/);
}
function ks(e) {
  return e.classList || new Ku(e);
}
function Ku(e) {
  this._node = e, this._names = Xu(e.getAttribute("class") || "");
}
Ku.prototype = {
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
function ju(e, t) {
  for (var n = ks(e), o = -1, i = t.length; ++o < i; )
    n.add(t[o]);
}
function Zu(e, t) {
  for (var n = ks(e), o = -1, i = t.length; ++o < i; )
    n.remove(t[o]);
}
function qp(e) {
  return function() {
    ju(this, e);
  };
}
function Jp(e) {
  return function() {
    Zu(this, e);
  };
}
function Qp(e, t) {
  return function() {
    (t.apply(this, arguments) ? ju : Zu)(this, e);
  };
}
function eg(e, t) {
  var n = Xu(e + "");
  if (arguments.length < 2) {
    for (var o = ks(this.node()), i = -1, r = n.length; ++i < r; )
      if (!o.contains(n[i]))
        return !1;
    return !0;
  }
  return this.each((typeof t == "function" ? Qp : t ? qp : Jp)(n, t));
}
function tg() {
  this.textContent = "";
}
function ng(e) {
  return function() {
    this.textContent = e;
  };
}
function og(e) {
  return function() {
    var t = e.apply(this, arguments);
    this.textContent = t ?? "";
  };
}
function ig(e) {
  return arguments.length ? this.each(e == null ? tg : (typeof e == "function" ? og : ng)(e)) : this.node().textContent;
}
function rg() {
  this.innerHTML = "";
}
function sg(e) {
  return function() {
    this.innerHTML = e;
  };
}
function lg(e) {
  return function() {
    var t = e.apply(this, arguments);
    this.innerHTML = t ?? "";
  };
}
function ag(e) {
  return arguments.length ? this.each(e == null ? rg : (typeof e == "function" ? lg : sg)(e)) : this.node().innerHTML;
}
function ug() {
  this.nextSibling && this.parentNode.appendChild(this);
}
function cg() {
  return this.each(ug);
}
function dg() {
  this.previousSibling && this.parentNode.insertBefore(this, this.parentNode.firstChild);
}
function fg() {
  return this.each(dg);
}
function hg(e) {
  var t = typeof e == "function" ? e : Lu(e);
  return this.select(function() {
    return this.appendChild(t.apply(this, arguments));
  });
}
function pg() {
  return null;
}
function gg(e, t) {
  var n = typeof e == "function" ? e : Lu(e), o = t == null ? pg : typeof t == "function" ? t : Ns(t);
  return this.select(function() {
    return this.insertBefore(n.apply(this, arguments), o.apply(this, arguments) || null);
  });
}
function vg() {
  var e = this.parentNode;
  e && e.removeChild(this);
}
function mg() {
  return this.each(vg);
}
function yg() {
  var e = this.cloneNode(!1), t = this.parentNode;
  return t ? t.insertBefore(e, this.nextSibling) : e;
}
function _g() {
  var e = this.cloneNode(!0), t = this.parentNode;
  return t ? t.insertBefore(e, this.nextSibling) : e;
}
function wg(e) {
  return this.select(e ? _g : yg);
}
function bg(e) {
  return arguments.length ? this.property("__data__", e) : this.node().__data__;
}
function xg(e) {
  return function(t) {
    e.call(this, t, this.__data__);
  };
}
function Sg(e) {
  return e.trim().split(/^|\s+/).map(function(t) {
    var n = "", o = t.indexOf(".");
    return o >= 0 && (n = t.slice(o + 1), t = t.slice(0, o)), { type: t, name: n };
  });
}
function Eg(e) {
  return function() {
    var t = this.__on;
    if (t) {
      for (var n = 0, o = -1, i = t.length, r; n < i; ++n)
        r = t[n], (!e.type || r.type === e.type) && r.name === e.name ? this.removeEventListener(r.type, r.listener, r.options) : t[++o] = r;
      ++o ? t.length = o : delete this.__on;
    }
  };
}
function Cg(e, t, n) {
  return function() {
    var o = this.__on, i, r = xg(t);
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
function Ng(e, t, n) {
  var o = Sg(e + ""), i, r = o.length, s;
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
  for (l = t ? Cg : Eg, i = 0; i < r; ++i)
    this.each(l(o[i], t, n));
  return this;
}
function qu(e, t, n) {
  var o = Wu(e), i = o.CustomEvent;
  typeof i == "function" ? i = new i(t, n) : (i = o.document.createEvent("Event"), n ? (i.initEvent(t, n.bubbles, n.cancelable), i.detail = n.detail) : i.initEvent(t, !1, !1)), e.dispatchEvent(i);
}
function kg(e, t) {
  return function() {
    return qu(this, e, t);
  };
}
function Tg(e, t) {
  return function() {
    return qu(this, e, t.apply(this, arguments));
  };
}
function Mg(e, t) {
  return this.each((typeof t == "function" ? Tg : kg)(e, t));
}
function* Ig() {
  for (var e = this._groups, t = 0, n = e.length; t < n; ++t)
    for (var o = e[t], i = 0, r = o.length, s; i < r; ++i)
      (s = o[i]) && (yield s);
}
var Ju = [null];
function _t(e, t) {
  this._groups = e, this._parents = t;
}
function Wo() {
  return new _t([[document.documentElement]], Ju);
}
function $g() {
  return this;
}
_t.prototype = Wo.prototype = {
  constructor: _t,
  select: op,
  selectAll: lp,
  selectChild: dp,
  selectChildren: gp,
  filter: vp,
  data: xp,
  enter: mp,
  exit: Ep,
  join: Cp,
  merge: Np,
  selection: $g,
  order: kp,
  sort: Tp,
  call: Ip,
  nodes: $p,
  node: Pp,
  size: Ap,
  empty: Dp,
  each: Op,
  attr: Fp,
  style: Wp,
  property: Zp,
  classed: eg,
  text: ig,
  html: ag,
  raise: cg,
  lower: fg,
  append: hg,
  insert: gg,
  remove: mg,
  clone: wg,
  datum: bg,
  on: Ng,
  dispatch: Mg,
  [Symbol.iterator]: Ig
};
function St(e) {
  return typeof e == "string" ? new _t([[document.querySelector(e)]], [document.documentElement]) : new _t([[e]], Ju);
}
function Pg(e) {
  let t;
  for (; t = e.sourceEvent; )
    e = t;
  return e;
}
function Pt(e, t) {
  if (e = Pg(e), t === void 0 && (t = e.currentTarget), t) {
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
const Ag = { passive: !1 }, Do = { capture: !0, passive: !1 };
function Cr(e) {
  e.stopImmediatePropagation();
}
function Xn(e) {
  e.preventDefault(), e.stopImmediatePropagation();
}
function Qu(e) {
  var t = e.document.documentElement, n = St(e).on("dragstart.drag", Xn, Do);
  "onselectstart" in t ? n.on("selectstart.drag", Xn, Do) : (t.__noselect = t.style.MozUserSelect, t.style.MozUserSelect = "none");
}
function ec(e, t) {
  var n = e.document.documentElement, o = St(e).on("dragstart.drag", null);
  t && (o.on("click.drag", Xn, Do), setTimeout(function() {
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
function Dg(e) {
  return !e.ctrlKey && !e.button;
}
function Og() {
  return this.parentNode;
}
function Rg(e, t) {
  return t ?? { x: e.x, y: e.y };
}
function Vg() {
  return navigator.maxTouchPoints || "ontouchstart" in this;
}
function Bg() {
  var e = Dg, t = Og, n = Rg, o = Vg, i = {}, r = or("start", "drag", "end"), s = 0, l, a, u, c, f = 0;
  function g(N) {
    N.on("mousedown.drag", y).filter(o).on("touchstart.drag", M).on("touchmove.drag", $, Ag).on("touchend.drag touchcancel.drag", V).style("touch-action", "none").style("-webkit-tap-highlight-color", "rgba(0,0,0,0)");
  }
  function y(N, Y) {
    if (!(c || !e.call(this, N, Y))) {
      var Z = S(this, t.call(this, N, Y), N, Y, "mouse");
      Z && (St(N.view).on("mousemove.drag", k, Do).on("mouseup.drag", E, Do), Qu(N.view), Cr(N), u = !1, l = N.clientX, a = N.clientY, Z("start", N));
    }
  }
  function k(N) {
    if (Xn(N), !u) {
      var Y = N.clientX - l, Z = N.clientY - a;
      u = Y * Y + Z * Z > f;
    }
    i.mouse("drag", N);
  }
  function E(N) {
    St(N.view).on("mousemove.drag mouseup.drag", null), ec(N.view, u), Xn(N), i.mouse("end", N);
  }
  function M(N, Y) {
    if (e.call(this, N, Y)) {
      var Z = N.changedTouches, q = t.call(this, N, Y), X = Z.length, oe, J;
      for (oe = 0; oe < X; ++oe)
        (J = S(this, q, N, Y, Z[oe].identifier, Z[oe])) && (Cr(N), J("start", N, Z[oe]));
    }
  }
  function $(N) {
    var Y = N.changedTouches, Z = Y.length, q, X;
    for (q = 0; q < Z; ++q)
      (X = i[Y[q].identifier]) && (Xn(N), X("drag", N, Y[q]));
  }
  function V(N) {
    var Y = N.changedTouches, Z = Y.length, q, X;
    for (c && clearTimeout(c), c = setTimeout(function() {
      c = null;
    }, 500), q = 0; q < Z; ++q)
      (X = i[Y[q].identifier]) && (Cr(N), X("end", N, Y[q]));
  }
  function S(N, Y, Z, q, X, oe) {
    var J = r.copy(), W = Pt(oe || Z, Y), P, ce, T;
    if ((T = n.call(N, new jr("beforestart", {
      sourceEvent: Z,
      target: g,
      identifier: X,
      active: s,
      x: W[0],
      y: W[1],
      dx: 0,
      dy: 0,
      dispatch: J
    }), q)) != null)
      return P = T.x - W[0] || 0, ce = T.y - W[1] || 0, function G(A, L, F) {
        var Q = W, ee;
        switch (A) {
          case "start":
            i[X] = G, ee = s++;
            break;
          case "end":
            delete i[X], --s;
          case "drag":
            W = Pt(F || L, Y), ee = s;
            break;
        }
        J.call(
          A,
          N,
          new jr(A, {
            sourceEvent: L,
            subject: T,
            target: g,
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
  return g.filter = function(N) {
    return arguments.length ? (e = typeof N == "function" ? N : ni(!!N), g) : e;
  }, g.container = function(N) {
    return arguments.length ? (t = typeof N == "function" ? N : ni(N), g) : t;
  }, g.subject = function(N) {
    return arguments.length ? (n = typeof N == "function" ? N : ni(N), g) : n;
  }, g.touchable = function(N) {
    return arguments.length ? (o = typeof N == "function" ? N : ni(!!N), g) : o;
  }, g.on = function() {
    var N = r.on.apply(r, arguments);
    return N === r ? g : N;
  }, g.clickDistance = function(N) {
    return arguments.length ? (f = (N = +N) * N, g) : Math.sqrt(f);
  }, g;
}
function Ts(e, t, n) {
  e.prototype = t.prototype = n, n.constructor = e;
}
function tc(e, t) {
  var n = Object.create(e.prototype);
  for (var o in t)
    n[o] = t[o];
  return n;
}
function Xo() {
}
var Oo = 0.7, Di = 1 / Oo, Kn = "\\s*([+-]?\\d+)\\s*", Ro = "\\s*([+-]?(?:\\d*\\.)?\\d+(?:[eE][+-]?\\d+)?)\\s*", Bt = "\\s*([+-]?(?:\\d*\\.)?\\d+(?:[eE][+-]?\\d+)?)%\\s*", zg = /^#([0-9a-f]{3,8})$/, Hg = new RegExp(`^rgb\\(${Kn},${Kn},${Kn}\\)$`), Lg = new RegExp(`^rgb\\(${Bt},${Bt},${Bt}\\)$`), Fg = new RegExp(`^rgba\\(${Kn},${Kn},${Kn},${Ro}\\)$`), Ug = new RegExp(`^rgba\\(${Bt},${Bt},${Bt},${Ro}\\)$`), Gg = new RegExp(`^hsl\\(${Ro},${Bt},${Bt}\\)$`), Yg = new RegExp(`^hsla\\(${Ro},${Bt},${Bt},${Ro}\\)$`), Ol = {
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
Ts(Xo, $n, {
  copy(e) {
    return Object.assign(new this.constructor(), this, e);
  },
  displayable() {
    return this.rgb().displayable();
  },
  hex: Rl,
  // Deprecated! Use color.formatHex.
  formatHex: Rl,
  formatHex8: Wg,
  formatHsl: Xg,
  formatRgb: Vl,
  toString: Vl
});
function Rl() {
  return this.rgb().formatHex();
}
function Wg() {
  return this.rgb().formatHex8();
}
function Xg() {
  return nc(this).formatHsl();
}
function Vl() {
  return this.rgb().formatRgb();
}
function $n(e) {
  var t, n;
  return e = (e + "").trim().toLowerCase(), (t = zg.exec(e)) ? (n = t[1].length, t = parseInt(t[1], 16), n === 6 ? Bl(t) : n === 3 ? new mt(t >> 8 & 15 | t >> 4 & 240, t >> 4 & 15 | t & 240, (t & 15) << 4 | t & 15, 1) : n === 8 ? oi(t >> 24 & 255, t >> 16 & 255, t >> 8 & 255, (t & 255) / 255) : n === 4 ? oi(t >> 12 & 15 | t >> 8 & 240, t >> 8 & 15 | t >> 4 & 240, t >> 4 & 15 | t & 240, ((t & 15) << 4 | t & 15) / 255) : null) : (t = Hg.exec(e)) ? new mt(t[1], t[2], t[3], 1) : (t = Lg.exec(e)) ? new mt(t[1] * 255 / 100, t[2] * 255 / 100, t[3] * 255 / 100, 1) : (t = Fg.exec(e)) ? oi(t[1], t[2], t[3], t[4]) : (t = Ug.exec(e)) ? oi(t[1] * 255 / 100, t[2] * 255 / 100, t[3] * 255 / 100, t[4]) : (t = Gg.exec(e)) ? Ll(t[1], t[2] / 100, t[3] / 100, 1) : (t = Yg.exec(e)) ? Ll(t[1], t[2] / 100, t[3] / 100, t[4]) : Ol.hasOwnProperty(e) ? Bl(Ol[e]) : e === "transparent" ? new mt(NaN, NaN, NaN, 0) : null;
}
function Bl(e) {
  return new mt(e >> 16 & 255, e >> 8 & 255, e & 255, 1);
}
function oi(e, t, n, o) {
  return o <= 0 && (e = t = n = NaN), new mt(e, t, n, o);
}
function Kg(e) {
  return e instanceof Xo || (e = $n(e)), e ? (e = e.rgb(), new mt(e.r, e.g, e.b, e.opacity)) : new mt();
}
function Zr(e, t, n, o) {
  return arguments.length === 1 ? Kg(e) : new mt(e, t, n, o ?? 1);
}
function mt(e, t, n, o) {
  this.r = +e, this.g = +t, this.b = +n, this.opacity = +o;
}
Ts(mt, Zr, tc(Xo, {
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
    return new mt(Tn(this.r), Tn(this.g), Tn(this.b), Oi(this.opacity));
  },
  displayable() {
    return -0.5 <= this.r && this.r < 255.5 && -0.5 <= this.g && this.g < 255.5 && -0.5 <= this.b && this.b < 255.5 && 0 <= this.opacity && this.opacity <= 1;
  },
  hex: zl,
  // Deprecated! Use color.formatHex.
  formatHex: zl,
  formatHex8: jg,
  formatRgb: Hl,
  toString: Hl
}));
function zl() {
  return `#${Nn(this.r)}${Nn(this.g)}${Nn(this.b)}`;
}
function jg() {
  return `#${Nn(this.r)}${Nn(this.g)}${Nn(this.b)}${Nn((isNaN(this.opacity) ? 1 : this.opacity) * 255)}`;
}
function Hl() {
  const e = Oi(this.opacity);
  return `${e === 1 ? "rgb(" : "rgba("}${Tn(this.r)}, ${Tn(this.g)}, ${Tn(this.b)}${e === 1 ? ")" : `, ${e})`}`;
}
function Oi(e) {
  return isNaN(e) ? 1 : Math.max(0, Math.min(1, e));
}
function Tn(e) {
  return Math.max(0, Math.min(255, Math.round(e) || 0));
}
function Nn(e) {
  return e = Tn(e), (e < 16 ? "0" : "") + e.toString(16);
}
function Ll(e, t, n, o) {
  return o <= 0 ? e = t = n = NaN : n <= 0 || n >= 1 ? e = t = NaN : t <= 0 && (e = NaN), new Et(e, t, n, o);
}
function nc(e) {
  if (e instanceof Et)
    return new Et(e.h, e.s, e.l, e.opacity);
  if (e instanceof Xo || (e = $n(e)), !e)
    return new Et();
  if (e instanceof Et)
    return e;
  e = e.rgb();
  var t = e.r / 255, n = e.g / 255, o = e.b / 255, i = Math.min(t, n, o), r = Math.max(t, n, o), s = NaN, l = r - i, a = (r + i) / 2;
  return l ? (t === r ? s = (n - o) / l + (n < o) * 6 : n === r ? s = (o - t) / l + 2 : s = (t - n) / l + 4, l /= a < 0.5 ? r + i : 2 - r - i, s *= 60) : l = a > 0 && a < 1 ? 0 : s, new Et(s, l, a, e.opacity);
}
function Zg(e, t, n, o) {
  return arguments.length === 1 ? nc(e) : new Et(e, t, n, o ?? 1);
}
function Et(e, t, n, o) {
  this.h = +e, this.s = +t, this.l = +n, this.opacity = +o;
}
Ts(Et, Zg, tc(Xo, {
  brighter(e) {
    return e = e == null ? Di : Math.pow(Di, e), new Et(this.h, this.s, this.l * e, this.opacity);
  },
  darker(e) {
    return e = e == null ? Oo : Math.pow(Oo, e), new Et(this.h, this.s, this.l * e, this.opacity);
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
    return new Et(Fl(this.h), ii(this.s), ii(this.l), Oi(this.opacity));
  },
  displayable() {
    return (0 <= this.s && this.s <= 1 || isNaN(this.s)) && 0 <= this.l && this.l <= 1 && 0 <= this.opacity && this.opacity <= 1;
  },
  formatHsl() {
    const e = Oi(this.opacity);
    return `${e === 1 ? "hsl(" : "hsla("}${Fl(this.h)}, ${ii(this.s) * 100}%, ${ii(this.l) * 100}%${e === 1 ? ")" : `, ${e})`}`;
  }
}));
function Fl(e) {
  return e = (e || 0) % 360, e < 0 ? e + 360 : e;
}
function ii(e) {
  return Math.max(0, Math.min(1, e || 0));
}
function Nr(e, t, n) {
  return (e < 60 ? t + (n - t) * e / 60 : e < 180 ? n : e < 240 ? t + (n - t) * (240 - e) / 60 : t) * 255;
}
const Ms = (e) => () => e;
function qg(e, t) {
  return function(n) {
    return e + n * t;
  };
}
function Jg(e, t, n) {
  return e = Math.pow(e, n), t = Math.pow(t, n) - e, n = 1 / n, function(o) {
    return Math.pow(e + o * t, n);
  };
}
function Qg(e) {
  return (e = +e) == 1 ? oc : function(t, n) {
    return n - t ? Jg(t, n, e) : Ms(isNaN(t) ? n : t);
  };
}
function oc(e, t) {
  var n = t - e;
  return n ? qg(e, n) : Ms(isNaN(e) ? t : e);
}
const Ri = (function e(t) {
  var n = Qg(t);
  function o(i, r) {
    var s = n((i = Zr(i)).r, (r = Zr(r)).r), l = n(i.g, r.g), a = n(i.b, r.b), u = oc(i.opacity, r.opacity);
    return function(c) {
      return i.r = s(c), i.g = l(c), i.b = a(c), i.opacity = u(c), i + "";
    };
  }
  return o.gamma = e, o;
})(1);
function ev(e, t) {
  t || (t = []);
  var n = e ? Math.min(t.length, e.length) : 0, o = t.slice(), i;
  return function(r) {
    for (i = 0; i < n; ++i)
      o[i] = e[i] * (1 - r) + t[i] * r;
    return o;
  };
}
function tv(e) {
  return ArrayBuffer.isView(e) && !(e instanceof DataView);
}
function nv(e, t) {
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
function ov(e, t) {
  var n = /* @__PURE__ */ new Date();
  return e = +e, t = +t, function(o) {
    return n.setTime(e * (1 - o) + t * o), n;
  };
}
function Dt(e, t) {
  return e = +e, t = +t, function(n) {
    return e * (1 - n) + t * n;
  };
}
function iv(e, t) {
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
function rv(e) {
  return function() {
    return e;
  };
}
function sv(e) {
  return function(t) {
    return e(t) + "";
  };
}
function ic(e, t) {
  var n = qr.lastIndex = kr.lastIndex = 0, o, i, r, s = -1, l = [], a = [];
  for (e = e + "", t = t + ""; (o = qr.exec(e)) && (i = kr.exec(t)); )
    (r = i.index) > n && (r = t.slice(n, r), l[s] ? l[s] += r : l[++s] = r), (o = o[0]) === (i = i[0]) ? l[s] ? l[s] += i : l[++s] = i : (l[++s] = null, a.push({ i: s, x: Dt(o, i) })), n = kr.lastIndex;
  return n < t.length && (r = t.slice(n), l[s] ? l[s] += r : l[++s] = r), l.length < 2 ? a[0] ? sv(a[0].x) : rv(t) : (t = a.length, function(u) {
    for (var c = 0, f; c < t; ++c)
      l[(f = a[c]).i] = f.x(u);
    return l.join("");
  });
}
function Eo(e, t) {
  var n = typeof t, o;
  return t == null || n === "boolean" ? Ms(t) : (n === "number" ? Dt : n === "string" ? (o = $n(t)) ? (t = o, Ri) : ic : t instanceof $n ? Ri : t instanceof Date ? ov : tv(t) ? ev : Array.isArray(t) ? nv : typeof t.valueOf != "function" && typeof t.toString != "function" || isNaN(t) ? iv : Dt)(e, t);
}
var Ul = 180 / Math.PI, Jr = {
  translateX: 0,
  translateY: 0,
  rotate: 0,
  skewX: 0,
  scaleX: 1,
  scaleY: 1
};
function rc(e, t, n, o, i, r) {
  var s, l, a;
  return (s = Math.sqrt(e * e + t * t)) && (e /= s, t /= s), (a = e * n + t * o) && (n -= e * a, o -= t * a), (l = Math.sqrt(n * n + o * o)) && (n /= l, o /= l, a /= l), e * o < t * n && (e = -e, t = -t, a = -a, s = -s), {
    translateX: i,
    translateY: r,
    rotate: Math.atan2(t, e) * Ul,
    skewX: Math.atan(a) * Ul,
    scaleX: s,
    scaleY: l
  };
}
var ri;
function lv(e) {
  const t = new (typeof DOMMatrix == "function" ? DOMMatrix : WebKitCSSMatrix)(e + "");
  return t.isIdentity ? Jr : rc(t.a, t.b, t.c, t.d, t.e, t.f);
}
function av(e) {
  return e == null || (ri || (ri = document.createElementNS("http://www.w3.org/2000/svg", "g")), ri.setAttribute("transform", e), !(e = ri.transform.baseVal.consolidate())) ? Jr : (e = e.matrix, rc(e.a, e.b, e.c, e.d, e.e, e.f));
}
function sc(e, t, n, o) {
  function i(u) {
    return u.length ? u.pop() + " " : "";
  }
  function r(u, c, f, g, y, k) {
    if (u !== f || c !== g) {
      var E = y.push("translate(", null, t, null, n);
      k.push({ i: E - 4, x: Dt(u, f) }, { i: E - 2, x: Dt(c, g) });
    } else (f || g) && y.push("translate(" + f + t + g + n);
  }
  function s(u, c, f, g) {
    u !== c ? (u - c > 180 ? c += 360 : c - u > 180 && (u += 360), g.push({ i: f.push(i(f) + "rotate(", null, o) - 2, x: Dt(u, c) })) : c && f.push(i(f) + "rotate(" + c + o);
  }
  function l(u, c, f, g) {
    u !== c ? g.push({ i: f.push(i(f) + "skewX(", null, o) - 2, x: Dt(u, c) }) : c && f.push(i(f) + "skewX(" + c + o);
  }
  function a(u, c, f, g, y, k) {
    if (u !== f || c !== g) {
      var E = y.push(i(y) + "scale(", null, ",", null, ")");
      k.push({ i: E - 4, x: Dt(u, f) }, { i: E - 2, x: Dt(c, g) });
    } else (f !== 1 || g !== 1) && y.push(i(y) + "scale(" + f + "," + g + ")");
  }
  return function(u, c) {
    var f = [], g = [];
    return u = e(u), c = e(c), r(u.translateX, u.translateY, c.translateX, c.translateY, f, g), s(u.rotate, c.rotate, f, g), l(u.skewX, c.skewX, f, g), a(u.scaleX, u.scaleY, c.scaleX, c.scaleY, f, g), u = c = null, function(y) {
      for (var k = -1, E = g.length, M; ++k < E; )
        f[(M = g[k]).i] = M.x(y);
      return f.join("");
    };
  };
}
var uv = sc(lv, "px, ", "px)", "deg)"), cv = sc(av, ", ", ")", ")"), dv = 1e-12;
function Gl(e) {
  return ((e = Math.exp(e)) + 1 / e) / 2;
}
function fv(e) {
  return ((e = Math.exp(e)) - 1 / e) / 2;
}
function hv(e) {
  return ((e = Math.exp(2 * e)) - 1) / (e + 1);
}
const _i = (function e(t, n, o) {
  function i(r, s) {
    var l = r[0], a = r[1], u = r[2], c = s[0], f = s[1], g = s[2], y = c - l, k = f - a, E = y * y + k * k, M, $;
    if (E < dv)
      $ = Math.log(g / u) / t, M = function(q) {
        return [
          l + q * y,
          a + q * k,
          u * Math.exp(t * q * $)
        ];
      };
    else {
      var V = Math.sqrt(E), S = (g * g - u * u + o * E) / (2 * u * n * V), N = (g * g - u * u - o * E) / (2 * g * n * V), Y = Math.log(Math.sqrt(S * S + 1) - S), Z = Math.log(Math.sqrt(N * N + 1) - N);
      $ = (Z - Y) / t, M = function(q) {
        var X = q * $, oe = Gl(Y), J = u / (n * V) * (oe * hv(t * X + Y) - fv(Y));
        return [
          l + J * y,
          a + J * k,
          u * oe / Gl(t * X + Y)
        ];
      };
    }
    return M.duration = $ * 1e3 * t / Math.SQRT2, M;
  }
  return i.rho = function(r) {
    var s = Math.max(1e-3, +r), l = s * s, a = l * l;
    return e(s, l, a);
  }, i;
})(Math.SQRT2, 2, 4);
var eo = 0, ho = 0, uo = 0, lc = 1e3, Vi, po, Bi = 0, Pn = 0, rr = 0, Vo = typeof performance == "object" && performance.now ? performance : Date, ac = typeof window == "object" && window.requestAnimationFrame ? window.requestAnimationFrame.bind(window) : function(e) {
  setTimeout(e, 17);
};
function Is() {
  return Pn || (ac(pv), Pn = Vo.now() + rr);
}
function pv() {
  Pn = 0;
}
function zi() {
  this._call = this._time = this._next = null;
}
zi.prototype = uc.prototype = {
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
function uc(e, t, n) {
  var o = new zi();
  return o.restart(e, t, n), o;
}
function gv() {
  Is(), ++eo;
  for (var e = Vi, t; e; )
    (t = Pn - e._time) >= 0 && e._call.call(void 0, t), e = e._next;
  --eo;
}
function Yl() {
  Pn = (Bi = Vo.now()) + rr, eo = ho = 0;
  try {
    gv();
  } finally {
    eo = 0, mv(), Pn = 0;
  }
}
function vv() {
  var e = Vo.now(), t = e - Bi;
  t > lc && (rr -= t, Bi = e);
}
function mv() {
  for (var e, t = Vi, n, o = 1 / 0; t; )
    t._call ? (o > t._time && (o = t._time), e = t, t = t._next) : (n = t._next, t._next = null, t = e ? e._next = n : Vi = n);
  po = e, Qr(o);
}
function Qr(e) {
  if (!eo) {
    ho && (ho = clearTimeout(ho));
    var t = e - Pn;
    t > 24 ? (e < 1 / 0 && (ho = setTimeout(Yl, e - Vo.now() - rr)), uo && (uo = clearInterval(uo))) : (uo || (Bi = Vo.now(), uo = setInterval(vv, lc)), eo = 1, ac(Yl));
  }
}
function Wl(e, t, n) {
  var o = new zi();
  return t = t == null ? 0 : +t, o.restart((i) => {
    o.stop(), e(i + t);
  }, t, n), o;
}
var yv = or("start", "end", "cancel", "interrupt"), _v = [], cc = 0, Xl = 1, es = 2, wi = 3, Kl = 4, ts = 5, bi = 6;
function sr(e, t, n, o, i, r) {
  var s = e.__transition;
  if (!s)
    e.__transition = {};
  else if (n in s)
    return;
  wv(e, n, {
    name: t,
    index: o,
    // For context during callback.
    group: i,
    // For context during callback.
    on: yv,
    tween: _v,
    time: r.time,
    delay: r.delay,
    duration: r.duration,
    ease: r.ease,
    timer: null,
    state: cc
  });
}
function $s(e, t) {
  var n = kt(e, t);
  if (n.state > cc)
    throw new Error("too late; already scheduled");
  return n;
}
function Lt(e, t) {
  var n = kt(e, t);
  if (n.state > wi)
    throw new Error("too late; already running");
  return n;
}
function kt(e, t) {
  var n = e.__transition;
  if (!n || !(n = n[t]))
    throw new Error("transition not found");
  return n;
}
function wv(e, t, n) {
  var o = e.__transition, i;
  o[t] = n, n.timer = uc(r, 0, n.time);
  function r(u) {
    n.state = Xl, n.timer.restart(s, n.delay, n.time), n.delay <= u && s(u - n.delay);
  }
  function s(u) {
    var c, f, g, y;
    if (n.state !== Xl)
      return a();
    for (c in o)
      if (y = o[c], y.name === n.name) {
        if (y.state === wi)
          return Wl(s);
        y.state === Kl ? (y.state = bi, y.timer.stop(), y.on.call("interrupt", e, e.__data__, y.index, y.group), delete o[c]) : +c < t && (y.state = bi, y.timer.stop(), y.on.call("cancel", e, e.__data__, y.index, y.group), delete o[c]);
      }
    if (Wl(function() {
      n.state === wi && (n.state = Kl, n.timer.restart(l, n.delay, n.time), l(u));
    }), n.state = es, n.on.call("start", e, e.__data__, n.index, n.group), n.state === es) {
      for (n.state = wi, i = new Array(g = n.tween.length), c = 0, f = -1; c < g; ++c)
        (y = n.tween[c].value.call(e, e.__data__, n.index, n.group)) && (i[++f] = y);
      i.length = f + 1;
    }
  }
  function l(u) {
    for (var c = u < n.duration ? n.ease.call(null, u / n.duration) : (n.timer.restart(a), n.state = ts, 1), f = -1, g = i.length; ++f < g; )
      i[f].call(e, c);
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
function bv(e) {
  return this.each(function() {
    xi(this, e);
  });
}
function xv(e, t) {
  var n, o;
  return function() {
    var i = Lt(this, e), r = i.tween;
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
function Sv(e, t, n) {
  var o, i;
  if (typeof n != "function")
    throw new Error();
  return function() {
    var r = Lt(this, e), s = r.tween;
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
function Ev(e, t) {
  var n = this._id;
  if (e += "", arguments.length < 2) {
    for (var o = kt(this.node(), n).tween, i = 0, r = o.length, s; i < r; ++i)
      if ((s = o[i]).name === e)
        return s.value;
    return null;
  }
  return this.each((t == null ? xv : Sv)(n, e, t));
}
function Ps(e, t, n) {
  var o = e._id;
  return e.each(function() {
    var i = Lt(this, o);
    (i.value || (i.value = {}))[t] = n.apply(this, arguments);
  }), function(i) {
    return kt(i, o).value[t];
  };
}
function dc(e, t) {
  var n;
  return (typeof t == "number" ? Dt : t instanceof $n ? Ri : (n = $n(t)) ? (t = n, Ri) : ic)(e, t);
}
function Cv(e) {
  return function() {
    this.removeAttribute(e);
  };
}
function Nv(e) {
  return function() {
    this.removeAttributeNS(e.space, e.local);
  };
}
function kv(e, t, n) {
  var o, i = n + "", r;
  return function() {
    var s = this.getAttribute(e);
    return s === i ? null : s === o ? r : r = t(o = s, n);
  };
}
function Tv(e, t, n) {
  var o, i = n + "", r;
  return function() {
    var s = this.getAttributeNS(e.space, e.local);
    return s === i ? null : s === o ? r : r = t(o = s, n);
  };
}
function Mv(e, t, n) {
  var o, i, r;
  return function() {
    var s, l = n(this), a;
    return l == null ? void this.removeAttribute(e) : (s = this.getAttribute(e), a = l + "", s === a ? null : s === o && a === i ? r : (i = a, r = t(o = s, l)));
  };
}
function Iv(e, t, n) {
  var o, i, r;
  return function() {
    var s, l = n(this), a;
    return l == null ? void this.removeAttributeNS(e.space, e.local) : (s = this.getAttributeNS(e.space, e.local), a = l + "", s === a ? null : s === o && a === i ? r : (i = a, r = t(o = s, l)));
  };
}
function $v(e, t) {
  var n = ir(e), o = n === "transform" ? cv : dc;
  return this.attrTween(e, typeof t == "function" ? (n.local ? Iv : Mv)(n, o, Ps(this, "attr." + e, t)) : t == null ? (n.local ? Nv : Cv)(n) : (n.local ? Tv : kv)(n, o, t));
}
function Pv(e, t) {
  return function(n) {
    this.setAttribute(e, t.call(this, n));
  };
}
function Av(e, t) {
  return function(n) {
    this.setAttributeNS(e.space, e.local, t.call(this, n));
  };
}
function Dv(e, t) {
  var n, o;
  function i() {
    var r = t.apply(this, arguments);
    return r !== o && (n = (o = r) && Av(e, r)), n;
  }
  return i._value = t, i;
}
function Ov(e, t) {
  var n, o;
  function i() {
    var r = t.apply(this, arguments);
    return r !== o && (n = (o = r) && Pv(e, r)), n;
  }
  return i._value = t, i;
}
function Rv(e, t) {
  var n = "attr." + e;
  if (arguments.length < 2)
    return (n = this.tween(n)) && n._value;
  if (t == null)
    return this.tween(n, null);
  if (typeof t != "function")
    throw new Error();
  var o = ir(e);
  return this.tween(n, (o.local ? Dv : Ov)(o, t));
}
function Vv(e, t) {
  return function() {
    $s(this, e).delay = +t.apply(this, arguments);
  };
}
function Bv(e, t) {
  return t = +t, function() {
    $s(this, e).delay = t;
  };
}
function zv(e) {
  var t = this._id;
  return arguments.length ? this.each((typeof e == "function" ? Vv : Bv)(t, e)) : kt(this.node(), t).delay;
}
function Hv(e, t) {
  return function() {
    Lt(this, e).duration = +t.apply(this, arguments);
  };
}
function Lv(e, t) {
  return t = +t, function() {
    Lt(this, e).duration = t;
  };
}
function Fv(e) {
  var t = this._id;
  return arguments.length ? this.each((typeof e == "function" ? Hv : Lv)(t, e)) : kt(this.node(), t).duration;
}
function Uv(e, t) {
  if (typeof t != "function")
    throw new Error();
  return function() {
    Lt(this, e).ease = t;
  };
}
function Gv(e) {
  var t = this._id;
  return arguments.length ? this.each(Uv(t, e)) : kt(this.node(), t).ease;
}
function Yv(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    if (typeof n != "function")
      throw new Error();
    Lt(this, e).ease = n;
  };
}
function Wv(e) {
  if (typeof e != "function")
    throw new Error();
  return this.each(Yv(this._id, e));
}
function Xv(e) {
  typeof e != "function" && (e = Uu(e));
  for (var t = this._groups, n = t.length, o = new Array(n), i = 0; i < n; ++i)
    for (var r = t[i], s = r.length, l = o[i] = [], a, u = 0; u < s; ++u)
      (a = r[u]) && e.call(a, a.__data__, u, r) && l.push(a);
  return new on(o, this._parents, this._name, this._id);
}
function Kv(e) {
  if (e._id !== this._id)
    throw new Error();
  for (var t = this._groups, n = e._groups, o = t.length, i = n.length, r = Math.min(o, i), s = new Array(o), l = 0; l < r; ++l)
    for (var a = t[l], u = n[l], c = a.length, f = s[l] = new Array(c), g, y = 0; y < c; ++y)
      (g = a[y] || u[y]) && (f[y] = g);
  for (; l < o; ++l)
    s[l] = t[l];
  return new on(s, this._parents, this._name, this._id);
}
function jv(e) {
  return (e + "").trim().split(/^|\s+/).every(function(t) {
    var n = t.indexOf(".");
    return n >= 0 && (t = t.slice(0, n)), !t || t === "start";
  });
}
function Zv(e, t, n) {
  var o, i, r = jv(t) ? $s : Lt;
  return function() {
    var s = r(this, e), l = s.on;
    l !== o && (i = (o = l).copy()).on(t, n), s.on = i;
  };
}
function qv(e, t) {
  var n = this._id;
  return arguments.length < 2 ? kt(this.node(), n).on.on(e) : this.each(Zv(n, e, t));
}
function Jv(e) {
  return function() {
    var t = this.parentNode;
    for (var n in this.__transition)
      if (+n !== e)
        return;
    t && t.removeChild(this);
  };
}
function Qv() {
  return this.on("end.remove", Jv(this._id));
}
function em(e) {
  var t = this._name, n = this._id;
  typeof e != "function" && (e = Ns(e));
  for (var o = this._groups, i = o.length, r = new Array(i), s = 0; s < i; ++s)
    for (var l = o[s], a = l.length, u = r[s] = new Array(a), c, f, g = 0; g < a; ++g)
      (c = l[g]) && (f = e.call(c, c.__data__, g, l)) && ("__data__" in c && (f.__data__ = c.__data__), u[g] = f, sr(u[g], t, n, g, u, kt(c, n)));
  return new on(r, this._parents, t, n);
}
function tm(e) {
  var t = this._name, n = this._id;
  typeof e != "function" && (e = Fu(e));
  for (var o = this._groups, i = o.length, r = [], s = [], l = 0; l < i; ++l)
    for (var a = o[l], u = a.length, c, f = 0; f < u; ++f)
      if (c = a[f]) {
        for (var g = e.call(c, c.__data__, f, a), y, k = kt(c, n), E = 0, M = g.length; E < M; ++E)
          (y = g[E]) && sr(y, t, n, E, g, k);
        r.push(g), s.push(c);
      }
  return new on(r, s, t, n);
}
var nm = Wo.prototype.constructor;
function om() {
  return new nm(this._groups, this._parents);
}
function im(e, t) {
  var n, o, i;
  return function() {
    var r = Qn(this, e), s = (this.style.removeProperty(e), Qn(this, e));
    return r === s ? null : r === n && s === o ? i : i = t(n = r, o = s);
  };
}
function fc(e) {
  return function() {
    this.style.removeProperty(e);
  };
}
function rm(e, t, n) {
  var o, i = n + "", r;
  return function() {
    var s = Qn(this, e);
    return s === i ? null : s === o ? r : r = t(o = s, n);
  };
}
function sm(e, t, n) {
  var o, i, r;
  return function() {
    var s = Qn(this, e), l = n(this), a = l + "";
    return l == null && (a = l = (this.style.removeProperty(e), Qn(this, e))), s === a ? null : s === o && a === i ? r : (i = a, r = t(o = s, l));
  };
}
function lm(e, t) {
  var n, o, i, r = "style." + t, s = "end." + r, l;
  return function() {
    var a = Lt(this, e), u = a.on, c = a.value[r] == null ? l || (l = fc(t)) : void 0;
    (u !== n || i !== c) && (o = (n = u).copy()).on(s, i = c), a.on = o;
  };
}
function am(e, t, n) {
  var o = (e += "") == "transform" ? uv : dc;
  return t == null ? this.styleTween(e, im(e, o)).on("end.style." + e, fc(e)) : typeof t == "function" ? this.styleTween(e, sm(e, o, Ps(this, "style." + e, t))).each(lm(this._id, e)) : this.styleTween(e, rm(e, o, t), n).on("end.style." + e, null);
}
function um(e, t, n) {
  return function(o) {
    this.style.setProperty(e, t.call(this, o), n);
  };
}
function cm(e, t, n) {
  var o, i;
  function r() {
    var s = t.apply(this, arguments);
    return s !== i && (o = (i = s) && um(e, s, n)), o;
  }
  return r._value = t, r;
}
function dm(e, t, n) {
  var o = "style." + (e += "");
  if (arguments.length < 2)
    return (o = this.tween(o)) && o._value;
  if (t == null)
    return this.tween(o, null);
  if (typeof t != "function")
    throw new Error();
  return this.tween(o, cm(e, t, n ?? ""));
}
function fm(e) {
  return function() {
    this.textContent = e;
  };
}
function hm(e) {
  return function() {
    var t = e(this);
    this.textContent = t ?? "";
  };
}
function pm(e) {
  return this.tween("text", typeof e == "function" ? hm(Ps(this, "text", e)) : fm(e == null ? "" : e + ""));
}
function gm(e) {
  return function(t) {
    this.textContent = e.call(this, t);
  };
}
function vm(e) {
  var t, n;
  function o() {
    var i = e.apply(this, arguments);
    return i !== n && (t = (n = i) && gm(i)), t;
  }
  return o._value = e, o;
}
function mm(e) {
  var t = "text";
  if (arguments.length < 1)
    return (t = this.tween(t)) && t._value;
  if (e == null)
    return this.tween(t, null);
  if (typeof e != "function")
    throw new Error();
  return this.tween(t, vm(e));
}
function ym() {
  for (var e = this._name, t = this._id, n = hc(), o = this._groups, i = o.length, r = 0; r < i; ++r)
    for (var s = o[r], l = s.length, a, u = 0; u < l; ++u)
      if (a = s[u]) {
        var c = kt(a, t);
        sr(a, e, n, u, s, {
          time: c.time + c.delay + c.duration,
          delay: 0,
          duration: c.duration,
          ease: c.ease
        });
      }
  return new on(o, this._parents, e, n);
}
function _m() {
  var e, t, n = this, o = n._id, i = n.size();
  return new Promise(function(r, s) {
    var l = { value: s }, a = { value: function() {
      --i === 0 && r();
    } };
    n.each(function() {
      var u = Lt(this, o), c = u.on;
      c !== e && (t = (e = c).copy(), t._.cancel.push(l), t._.interrupt.push(l), t._.end.push(a)), u.on = t;
    }), i === 0 && r();
  });
}
var wm = 0;
function on(e, t, n, o) {
  this._groups = e, this._parents = t, this._name = n, this._id = o;
}
function hc() {
  return ++wm;
}
var Yt = Wo.prototype;
on.prototype = {
  constructor: on,
  select: em,
  selectAll: tm,
  selectChild: Yt.selectChild,
  selectChildren: Yt.selectChildren,
  filter: Xv,
  merge: Kv,
  selection: om,
  transition: ym,
  call: Yt.call,
  nodes: Yt.nodes,
  node: Yt.node,
  size: Yt.size,
  empty: Yt.empty,
  each: Yt.each,
  on: qv,
  attr: $v,
  attrTween: Rv,
  style: am,
  styleTween: dm,
  text: pm,
  textTween: mm,
  remove: Qv,
  tween: Ev,
  delay: zv,
  duration: Fv,
  ease: Gv,
  easeVarying: Wv,
  end: _m,
  [Symbol.iterator]: Yt[Symbol.iterator]
};
function bm(e) {
  return ((e *= 2) <= 1 ? e * e * e : (e -= 2) * e * e + 2) / 2;
}
var xm = {
  time: null,
  // Set on use.
  delay: 0,
  duration: 250,
  ease: bm
};
function Sm(e, t) {
  for (var n; !(n = e.__transition) || !(n = n[t]); )
    if (!(e = e.parentNode))
      throw new Error(`transition ${t} not found`);
  return n;
}
function Em(e) {
  var t, n;
  e instanceof on ? (t = e._id, e = e._name) : (t = hc(), (n = xm).time = Is(), e = e == null ? null : e + "");
  for (var o = this._groups, i = o.length, r = 0; r < i; ++r)
    for (var s = o[r], l = s.length, a, u = 0; u < l; ++u)
      (a = s[u]) && sr(a, e, t, u, s, n || Sm(a, t));
  return new on(o, this._parents, e, t);
}
Wo.prototype.interrupt = bv;
Wo.prototype.transition = Em;
const si = (e) => () => e;
function Cm(e, {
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
function Zt(e, t, n) {
  this.k = e, this.x = t, this.y = n;
}
Zt.prototype = {
  constructor: Zt,
  scale: function(e) {
    return e === 1 ? this : new Zt(this.k * e, this.x, this.y);
  },
  translate: function(e, t) {
    return e === 0 & t === 0 ? this : new Zt(this.k, this.x + this.k * e, this.y + this.k * t);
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
var to = new Zt(1, 0, 0);
Zt.prototype;
function Tr(e) {
  e.stopImmediatePropagation();
}
function co(e) {
  e.preventDefault(), e.stopImmediatePropagation();
}
function Nm(e) {
  return (!e.ctrlKey || e.type === "wheel") && !e.button;
}
function km() {
  var e = this;
  return e instanceof SVGElement ? (e = e.ownerSVGElement || e, e.hasAttribute("viewBox") ? (e = e.viewBox.baseVal, [[e.x, e.y], [e.x + e.width, e.y + e.height]]) : [[0, 0], [e.width.baseVal.value, e.height.baseVal.value]]) : [[0, 0], [e.clientWidth, e.clientHeight]];
}
function jl() {
  return this.__zoom || to;
}
function Tm(e) {
  return -e.deltaY * (e.deltaMode === 1 ? 0.05 : e.deltaMode ? 1 : 2e-3) * (e.ctrlKey ? 10 : 1);
}
function Mm() {
  return navigator.maxTouchPoints || "ontouchstart" in this;
}
function Im(e, t, n) {
  var o = e.invertX(t[0][0]) - n[0][0], i = e.invertX(t[1][0]) - n[1][0], r = e.invertY(t[0][1]) - n[0][1], s = e.invertY(t[1][1]) - n[1][1];
  return e.translate(
    i > o ? (o + i) / 2 : Math.min(0, o) || Math.max(0, i),
    s > r ? (r + s) / 2 : Math.min(0, r) || Math.max(0, s)
  );
}
function $m() {
  var e = Nm, t = km, n = Im, o = Tm, i = Mm, r = [0, 1 / 0], s = [[-1 / 0, -1 / 0], [1 / 0, 1 / 0]], l = 250, a = _i, u = or("start", "zoom", "end"), c, f, g, y = 500, k = 150, E = 0, M = 10;
  function $(T) {
    T.property("__zoom", jl).on("wheel.zoom", X, { passive: !1 }).on("mousedown.zoom", oe).on("dblclick.zoom", J).filter(i).on("touchstart.zoom", W).on("touchmove.zoom", P).on("touchend.zoom touchcancel.zoom", ce).style("-webkit-tap-highlight-color", "rgba(0,0,0,0)");
  }
  $.transform = function(T, G, A, L) {
    var F = T.selection ? T.selection() : T;
    F.property("__zoom", jl), T !== F ? Y(T, G, A, L) : F.interrupt().each(function() {
      Z(this, arguments).event(L).start().zoom(null, typeof G == "function" ? G.apply(this, arguments) : G).end();
    });
  }, $.scaleBy = function(T, G, A, L) {
    $.scaleTo(T, function() {
      var F = this.__zoom.k, Q = typeof G == "function" ? G.apply(this, arguments) : G;
      return F * Q;
    }, A, L);
  }, $.scaleTo = function(T, G, A, L) {
    $.transform(T, function() {
      var F = t.apply(this, arguments), Q = this.__zoom, ee = A == null ? N(F) : typeof A == "function" ? A.apply(this, arguments) : A, ie = Q.invert(ee), le = typeof G == "function" ? G.apply(this, arguments) : G;
      return n(S(V(Q, le), ee, ie), F, s);
    }, A, L);
  }, $.translateBy = function(T, G, A, L) {
    $.transform(T, function() {
      return n(this.__zoom.translate(
        typeof G == "function" ? G.apply(this, arguments) : G,
        typeof A == "function" ? A.apply(this, arguments) : A
      ), t.apply(this, arguments), s);
    }, null, L);
  }, $.translateTo = function(T, G, A, L, F) {
    $.transform(T, function() {
      var Q = t.apply(this, arguments), ee = this.__zoom, ie = L == null ? N(Q) : typeof L == "function" ? L.apply(this, arguments) : L;
      return n(to.translate(ie[0], ie[1]).scale(ee.k).translate(
        typeof G == "function" ? -G.apply(this, arguments) : -G,
        typeof A == "function" ? -A.apply(this, arguments) : -A
      ), Q, s);
    }, L, F);
  };
  function V(T, G) {
    return G = Math.max(r[0], Math.min(r[1], G)), G === T.k ? T : new Zt(G, T.x, T.y);
  }
  function S(T, G, A) {
    var L = G[0] - A[0] * T.k, F = G[1] - A[1] * T.k;
    return L === T.x && F === T.y ? T : new Zt(T.k, L, F);
  }
  function N(T) {
    return [(+T[0][0] + +T[1][0]) / 2, (+T[0][1] + +T[1][1]) / 2];
  }
  function Y(T, G, A, L) {
    T.on("start.zoom", function() {
      Z(this, arguments).event(L).start();
    }).on("interrupt.zoom end.zoom", function() {
      Z(this, arguments).event(L).end();
    }).tween("zoom", function() {
      var F = this, Q = arguments, ee = Z(F, Q).event(L), ie = t.apply(F, Q), le = A == null ? N(ie) : typeof A == "function" ? A.apply(F, Q) : A, we = Math.max(ie[1][0] - ie[0][0], ie[1][1] - ie[0][1]), Se = F.__zoom, ae = typeof G == "function" ? G.apply(F, Q) : G, re = a(Se.invert(le).concat(we / Se.k), ae.invert(le).concat(we / ae.k));
      return function(de) {
        if (de === 1)
          de = ae;
        else {
          var Ne = re(de), Ie = we / Ne[2];
          de = new Zt(Ie, le[0] - Ne[0] * Ie, le[1] - Ne[1] * Ie);
        }
        ee.zoom(null, de);
      };
    });
  }
  function Z(T, G, A) {
    return !A && T.__zooming || new q(T, G);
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
      var G = St(this.that).datum();
      u.call(
        T,
        this.that,
        new Cm(T, {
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
    var A = Z(this, G).event(T), L = this.__zoom, F = Math.max(r[0], Math.min(r[1], L.k * Math.pow(2, o.apply(this, arguments)))), Q = Pt(T);
    if (A.wheel)
      (A.mouse[0][0] !== Q[0] || A.mouse[0][1] !== Q[1]) && (A.mouse[1] = L.invert(A.mouse[0] = Q)), clearTimeout(A.wheel);
    else {
      if (L.k === F)
        return;
      A.mouse = [Q, L.invert(Q)], xi(this), A.start();
    }
    co(T), A.wheel = setTimeout(ee, k), A.zoom("mouse", n(S(V(L, F), A.mouse[0], A.mouse[1]), A.extent, s));
    function ee() {
      A.wheel = null, A.end();
    }
  }
  function oe(T, ...G) {
    if (g || !e.apply(this, arguments))
      return;
    var A = T.currentTarget, L = Z(this, G, !0).event(T), F = St(T.view).on("mousemove.zoom", le, !0).on("mouseup.zoom", we, !0), Q = Pt(T, A), ee = T.clientX, ie = T.clientY;
    Qu(T.view), Tr(T), L.mouse = [Q, this.__zoom.invert(Q)], xi(this), L.start();
    function le(Se) {
      if (co(Se), !L.moved) {
        var ae = Se.clientX - ee, re = Se.clientY - ie;
        L.moved = ae * ae + re * re > E;
      }
      L.event(Se).zoom("mouse", n(S(L.that.__zoom, L.mouse[0] = Pt(Se, A), L.mouse[1]), L.extent, s));
    }
    function we(Se) {
      F.on("mousemove.zoom mouseup.zoom", null), ec(Se.view, L.moved), co(Se), L.event(Se).end();
    }
  }
  function J(T, ...G) {
    if (e.apply(this, arguments)) {
      var A = this.__zoom, L = Pt(T.changedTouches ? T.changedTouches[0] : T, this), F = A.invert(L), Q = A.k * (T.shiftKey ? 0.5 : 2), ee = n(S(V(A, Q), L, F), t.apply(this, G), s);
      co(T), l > 0 ? St(this).transition().duration(l).call(Y, ee, L, T) : St(this).call($.transform, ee, L, T);
    }
  }
  function W(T, ...G) {
    if (e.apply(this, arguments)) {
      var A = T.touches, L = A.length, F = Z(this, G, T.changedTouches.length === L).event(T), Q, ee, ie, le;
      for (Tr(T), ee = 0; ee < L; ++ee)
        ie = A[ee], le = Pt(ie, this), le = [le, this.__zoom.invert(le), ie.identifier], F.touch0 ? !F.touch1 && F.touch0[2] !== le[2] && (F.touch1 = le, F.taps = 0) : (F.touch0 = le, Q = !0, F.taps = 1 + !!c);
      c && (c = clearTimeout(c)), Q && (F.taps < 2 && (f = le[0], c = setTimeout(function() {
        c = null;
      }, y)), xi(this), F.start());
    }
  }
  function P(T, ...G) {
    if (this.__zooming) {
      var A = Z(this, G).event(T), L = T.changedTouches, F = L.length, Q, ee, ie, le;
      for (co(T), Q = 0; Q < F; ++Q)
        ee = L[Q], ie = Pt(ee, this), A.touch0 && A.touch0[2] === ee.identifier ? A.touch0[0] = ie : A.touch1 && A.touch1[2] === ee.identifier && (A.touch1[0] = ie);
      if (ee = A.that.__zoom, A.touch1) {
        var we = A.touch0[0], Se = A.touch0[1], ae = A.touch1[0], re = A.touch1[1], de = (de = ae[0] - we[0]) * de + (de = ae[1] - we[1]) * de, Ne = (Ne = re[0] - Se[0]) * Ne + (Ne = re[1] - Se[1]) * Ne;
        ee = V(ee, Math.sqrt(de / Ne)), ie = [(we[0] + ae[0]) / 2, (we[1] + ae[1]) / 2], le = [(Se[0] + re[0]) / 2, (Se[1] + re[1]) / 2];
      } else if (A.touch0)
        ie = A.touch0[0], le = A.touch0[1];
      else
        return;
      A.zoom("touch", n(S(ee, ie, le), A.extent, s));
    }
  }
  function ce(T, ...G) {
    if (this.__zooming) {
      var A = Z(this, G).event(T), L = T.changedTouches, F = L.length, Q, ee;
      for (Tr(T), g && clearTimeout(g), g = setTimeout(function() {
        g = null;
      }, y), Q = 0; Q < F; ++Q)
        ee = L[Q], A.touch0 && A.touch0[2] === ee.identifier ? delete A.touch0 : A.touch1 && A.touch1[2] === ee.identifier && delete A.touch1;
      if (A.touch1 && !A.touch0 && (A.touch0 = A.touch1, delete A.touch1), A.touch0)
        A.touch0[1] = this.__zoom.invert(A.touch0[0]);
      else if (A.end(), A.taps === 2 && (ee = Pt(ee, this), Math.hypot(f[0] - ee[0], f[1] - ee[1]) < M)) {
        var ie = St(this).on("dblclick.zoom");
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
    return arguments.length ? (E = (T = +T) * T, $) : Math.sqrt(E);
  }, $.tapDistance = function(T) {
    return arguments.length ? (M = +T, $) : M;
  }, $;
}
var fe = /* @__PURE__ */ ((e) => (e.Left = "left", e.Top = "top", e.Right = "right", e.Bottom = "bottom", e))(fe || {}), As = /* @__PURE__ */ ((e) => (e.Partial = "partial", e.Full = "full", e))(As || {}), En = /* @__PURE__ */ ((e) => (e.Bezier = "default", e.SimpleBezier = "simple-bezier", e.Straight = "straight", e.Step = "step", e.SmoothStep = "smoothstep", e))(En || {}), pn = /* @__PURE__ */ ((e) => (e.Strict = "strict", e.Loose = "loose", e))(pn || {}), ns = /* @__PURE__ */ ((e) => (e.Arrow = "arrow", e.ArrowClosed = "arrowclosed", e))(ns || {}), Co = /* @__PURE__ */ ((e) => (e.Free = "free", e.Vertical = "vertical", e.Horizontal = "horizontal", e))(Co || {}), pc = /* @__PURE__ */ ((e) => (e.TopLeft = "top-left", e.TopCenter = "top-center", e.TopRight = "top-right", e.BottomLeft = "bottom-left", e.BottomCenter = "bottom-center", e.BottomRight = "bottom-right", e))(pc || {});
const Pm = ["INPUT", "SELECT", "TEXTAREA"], Am = typeof document < "u" ? document : null;
function os(e) {
  var t, n;
  const o = ((n = (t = e.composedPath) == null ? void 0 : t.call(e)) == null ? void 0 : n[0]) || e.target, i = typeof o?.hasAttribute == "function" ? o.hasAttribute("contenteditable") : !1, r = typeof o?.closest == "function" ? o.closest(".nokey") : null;
  return Pm.includes(o?.nodeName) || i || !!r;
}
function Dm(e) {
  return e.ctrlKey || e.metaKey || e.shiftKey || e.altKey;
}
function Zl(e, t, n, o) {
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
function Om(e, t) {
  return (n) => {
    if (!n.code && !n.key)
      return !1;
    const o = Rm(n.code, e);
    return Array.isArray(e) ? e.some((i) => Zl(n[o], i, t, n.type === "keyup")) : Zl(n[o], e, t, n.type === "keyup");
  };
}
function Rm(e, t) {
  return t.includes(e) ? "code" : "key";
}
function No(e, t) {
  const n = ve(() => ke(t?.target) ?? Am), o = fn(ke(e) === !0);
  let i = !1;
  const r = /* @__PURE__ */ new Set();
  let s = a(ke(e));
  Te(
    () => ke(e),
    (u, c) => {
      typeof c == "boolean" && typeof u != "boolean" && l(), s = a(u);
    },
    {
      immediate: !0
    }
  ), Hu(["blur", "contextmenu"], l), Pl(
    (...u) => s(...u),
    (u) => {
      var c, f;
      const g = ke(t?.actInsideInputWithModifier) ?? !0, y = ke(t?.preventDefault) ?? !1;
      if (i = Dm(u), (!i || i && !g) && os(u))
        return;
      const E = ((f = (c = u.composedPath) == null ? void 0 : c.call(u)) == null ? void 0 : f[0]) || u.target, M = E?.nodeName === "BUTTON" || E?.nodeName === "A";
      !y && (i || !M) && u.preventDefault(), o.value = !0;
    },
    { eventName: "keydown", target: n }
  ), Pl(
    (...u) => s(...u),
    (u) => {
      const c = ke(t?.actInsideInputWithModifier) ?? !0;
      if (o.value) {
        if ((!i || i && !c) && os(u))
          return;
        i = !1, o.value = !1;
      }
    },
    { eventName: "keyup", target: n }
  );
  function l() {
    i = !1, r.clear(), o.value = ke(e) === !0;
  }
  function a(u) {
    return u === null ? (l(), () => !1) : typeof u == "boolean" ? (l(), o.value = u, () => !1) : Array.isArray(u) || typeof u == "string" ? Om(u, r) : u;
  }
  return o;
}
const gc = "vue-flow__node-desc", vc = "vue-flow__edge-desc", Vm = "vue-flow__aria-live", mc = ["Enter", " ", "Escape"], jn = {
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
function An(e, t = 0, n = 1) {
  return Math.min(Math.max(e, t), n);
}
function yc(e, t) {
  return {
    x: An(e.x, t[0][0], t[1][0]),
    y: An(e.y, t[0][1], t[1][1])
  };
}
function ql(e) {
  const t = e.getRootNode();
  return "elementFromPoint" in t ? t : window.document;
}
function gn(e) {
  return e && typeof e == "object" && "id" in e && "source" in e && "target" in e;
}
function Mn(e) {
  return e && typeof e == "object" && "id" in e && "position" in e && !gn(e);
}
function go(e) {
  return Mn(e) && "computedPosition" in e;
}
function li(e) {
  return !Number.isNaN(e) && Number.isFinite(e);
}
function Bm(e) {
  return li(e.width) && li(e.height) && li(e.x) && li(e.y);
}
function zm(e, t, n) {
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
function _c(e, t, n) {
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
function wc(e, t, n, o) {
  const i = typeof e == "string" ? e : e.id, r = /* @__PURE__ */ new Set(), s = o === "source" ? "target" : "source";
  for (const l of n)
    l[s] === i && r.add(l[o]);
  return t.filter((l) => r.has(l.id));
}
function Hm(...e) {
  if (e.length === 3) {
    const [r, s, l] = e;
    return wc(r, s, l, "target");
  }
  const [t, n] = e, o = typeof t == "string" ? t : t.id;
  return n.filter((r) => gn(r) && r.source === o).map((r) => n.find((s) => Mn(s) && s.id === r.target));
}
function Lm(...e) {
  if (e.length === 3) {
    const [r, s, l] = e;
    return wc(r, s, l, "source");
  }
  const [t, n] = e, o = typeof t == "string" ? t : t.id;
  return n.filter((r) => gn(r) && r.target === o).map((r) => n.find((s) => Mn(s) && s.id === r.source));
}
function bc({ source: e, sourceHandle: t, target: n, targetHandle: o }) {
  return `vueflow__edge-${e}${t ?? ""}-${n}${o ?? ""}`;
}
function Fm(e, t) {
  return t.some(
    (n) => gn(n) && n.source === e.source && n.target === e.target && (n.sourceHandle === e.sourceHandle || !n.sourceHandle && !e.sourceHandle) && (n.targetHandle === e.targetHandle || !n.targetHandle && !e.targetHandle)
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
function Um(e, t) {
  return {
    x: Math.min(e.x, t.x),
    y: Math.min(e.y, t.y),
    x2: Math.max(e.x2, t.x2),
    y2: Math.max(e.y2, t.y2)
  };
}
function xc({ x: e, y: t, width: n, height: o }) {
  return {
    x: e,
    y: t,
    x2: e + n,
    y2: t + o
  };
}
function Gm({ x: e, y: t, x2: n, y2: o }) {
  return {
    x: e,
    y: t,
    width: n - e,
    height: o - t
  };
}
function Sc(e) {
  let t = {
    x: Number.POSITIVE_INFINITY,
    y: Number.POSITIVE_INFINITY,
    x2: Number.NEGATIVE_INFINITY,
    y2: Number.NEGATIVE_INFINITY
  };
  for (let n = 0; n < e.length; n++) {
    const o = e[n];
    t = Um(
      t,
      xc({
        ...o.computedPosition,
        ...o.dimensions
      })
    );
  }
  return Gm(t);
}
function Ec(e, t, n = { x: 0, y: 0, zoom: 1 }, o = !1, i = !1) {
  const r = {
    ...zo(t, n),
    width: t.width / n.zoom,
    height: t.height / n.zoom
  }, s = [];
  for (const l of e) {
    const { dimensions: a, selectable: u = !0, hidden: c = !1 } = l, f = a.width ?? l.width ?? null, g = a.height ?? l.height ?? null;
    if (i && !u || c)
      continue;
    const y = Li(r, Hi(l)), k = f === null || g === null, E = o && y > 0, M = (f ?? 0) * (g ?? 0);
    (k || E || y >= M || l.dragging) && s.push(l);
  }
  return s;
}
function Cc(e, t) {
  const n = /* @__PURE__ */ new Set();
  if (typeof e == "string")
    n.add(e);
  else if (e.length >= 1)
    for (const o of e)
      n.add(o.id);
  return t.filter((o) => n.has(o.source) || n.has(o.target));
}
function Bn(e, t) {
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
function Ym(e, t, n) {
  if (typeof e == "string" || typeof e == "number") {
    const o = Bn(e, n), i = Bn(e, t);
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
    const o = Bn(e.top ?? e.y ?? 0, n), i = Bn(e.bottom ?? e.y ?? 0, n), r = Bn(e.left ?? e.x ?? 0, t), s = Bn(e.right ?? e.x ?? 0, t);
    return { top: o, right: s, bottom: i, left: r, x: r + s, y: o + i };
  }
  return { top: 0, right: 0, bottom: 0, left: 0, x: 0, y: 0 };
}
function Wm(e, t, n, o, i, r) {
  const { x: s, y: l } = Bo(e, { x: t, y: n, zoom: o }), { x: a, y: u } = Bo(
    { x: e.x + e.width, y: e.y + e.height },
    {
      x: t,
      y: n,
      zoom: o
    }
  ), c = i - a, f = r - u;
  return {
    left: Math.floor(s),
    top: Math.floor(l),
    right: Math.floor(c),
    bottom: Math.floor(f)
  };
}
function Jl(e, t, n, o, i, r = 0.1) {
  const s = Ym(r, t, n), l = (t - s.x) / e.width, a = (n - s.y) / e.height, u = Math.min(l, a), c = An(u, o, i), f = e.x + e.width / 2, g = e.y + e.height / 2, y = t / 2 - f * c, k = n / 2 - g * c, E = Wm(e, y, k, c, t, n), M = {
    left: Math.min(E.left - s.left, 0),
    top: Math.min(E.top - s.top, 0),
    right: Math.min(E.right - s.right, 0),
    bottom: Math.min(E.bottom - s.bottom, 0)
  };
  return {
    x: y - M.left + M.right,
    y: k - M.top + M.bottom,
    zoom: c
  };
}
function Xm(e, t) {
  return {
    x: t.x + e.x,
    y: t.y + e.y,
    z: (e.z > t.z ? e.z : t.z) + 1
  };
}
function Nc(e, t) {
  if (!e.parentNode)
    return !1;
  const n = t.get(e.parentNode);
  return n ? n.selected ? !0 : Nc(n, t) : !1;
}
function Ho(e, t) {
  return typeof e > "u" ? "" : typeof e == "string" ? e : `${t ? `${t}__` : ""}${Object.keys(e).sort().map((o) => `${o}=${e[o]}`).join("&")}`;
}
function Ql(e) {
  const t = e.ctrlKey && Fi() ? 10 : 1;
  return -e.deltaY * (e.deltaMode === 1 ? 0.05 : e.deltaMode ? 1 : 2e-3) * t;
}
function ea(e, t, n) {
  return e < t ? An(Math.abs(e - t), 1, t) / t : e > n ? -An(Math.abs(e - n), 1, t) / t : 0;
}
function kc(e, t, n = 15, o = 40) {
  const i = ea(e.x, o, t.width - o) * n, r = ea(e.y, o, t.height - o) * n;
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
function ta(e, t) {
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
              a && go(a) && (!!a.dimensions.width && !!a.dimensions.height ? Mr(s, a) : bt(() => {
                Mr(s, a);
              }));
            }
            break;
        }
  return t;
}
function ln(e, t) {
  return {
    id: e,
    type: "select",
    selected: t
  };
}
function na(e) {
  return {
    item: e,
    type: "add"
  };
}
function oa(e) {
  return {
    id: e,
    type: "remove"
  };
}
function ia(e, t, n, o, i) {
  return {
    id: e,
    source: t,
    target: n,
    sourceHandle: o || null,
    targetHandle: i || null,
    type: "remove"
  };
}
function cn(e, t = /* @__PURE__ */ new Set(), n = !1) {
  const o = [];
  for (const [i, r] of e) {
    const s = t.has(i);
    !(r.selected === void 0 && !s) && r.selected !== s && (n && (r.selected = s), o.push(ln(r.id, s)));
  }
  return o;
}
const ra = () => {
};
function ue(e) {
  const t = /* @__PURE__ */ new Set();
  let n = ra, o = () => !1;
  const i = () => t.size > 0 || o(), r = (g) => {
    n = g;
  }, s = () => {
    n = ra;
  }, l = (g) => {
    o = g;
  }, a = () => {
    o = () => !1;
  }, u = (g) => {
    t.delete(g);
  };
  return {
    on: (g) => {
      t.add(g);
      const y = () => u(g);
      return Ao(y), { off: y };
    },
    off: u,
    trigger: (g) => {
      const y = [n];
      return i() ? y.push(...t) : e && y.push(e), Promise.allSettled(y.map((k) => k(g)));
    },
    hasListeners: i,
    listeners: t,
    setEmitter: r,
    removeEmitter: s,
    setHasEmitListeners: l,
    removeHasEmitListeners: a
  };
}
function sa(e, t, n) {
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
function Km(e, t, n, o) {
  var i, r;
  const s = /* @__PURE__ */ new Map();
  for (const [l, a] of e)
    (a.selected || a.id === o) && (!a.parentNode || !Nc(a, e)) && (a.draggable || t && typeof a.draggable > "u") && e.get(l) && s.set(l, {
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
function Tc(e) {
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
function jm(e, t, n) {
  const [o, i, r, s] = typeof e != "string" ? Tc(e.padding) : [0, 0, 0, 0];
  return n && typeof n.computedPosition.x < "u" && typeof n.computedPosition.y < "u" && typeof n.dimensions.width < "u" && typeof n.dimensions.height < "u" ? [
    [n.computedPosition.x + s, n.computedPosition.y + o],
    [
      n.computedPosition.x + n.dimensions.width - i,
      n.computedPosition.y + n.dimensions.height - r
    ]
  ] : !1;
}
function Zm(e, t, n, o) {
  let i = e.extent || n;
  if ((i === "parent" || !Array.isArray(i) && i?.range === "parent") && !e.expandParent)
    if (e.parentNode && o && e.dimensions.width && e.dimensions.height) {
      const r = jm(i, e, o);
      r && (i = r);
    } else
      t(new et(je.NODE_EXTENT_INVALID, e.id)), i = n;
  else if (Array.isArray(i)) {
    const r = o?.computedPosition.x || 0, s = o?.computedPosition.y || 0;
    i = [
      [i[0][0] + r, i[0][1] + s],
      [i[1][0] + r, i[1][1] + s]
    ];
  } else if (i !== "parent" && i?.range && Array.isArray(i.range)) {
    const [r, s, l, a] = Tc(i.padding), u = o?.computedPosition.x || 0, c = o?.computedPosition.y || 0;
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
function qm({ width: e, height: t }, n) {
  return [n[0], [n[1][0] - (e || 0), n[1][1] - (t || 0)]];
}
function Ds(e, t, n, o, i) {
  const r = qm(e.dimensions, Zm(e, n, o, i)), s = yc(t, r);
  return {
    position: {
      x: s.x - (i?.computedPosition.x || 0),
      y: s.y - (i?.computedPosition.y || 0)
    },
    computedPosition: s
  };
}
function no(e, t, n = fe.Left, o = !1) {
  const i = (t?.x ?? 0) + e.computedPosition.x, r = (t?.y ?? 0) + e.computedPosition.y, { width: s, height: l } = t ?? ty(e);
  if (o)
    return { x: i + s / 2, y: r + l / 2 };
  switch (t?.position ?? n) {
    case fe.Top:
      return { x: i + s / 2, y: r };
    case fe.Right:
      return { x: i + s, y: r + l / 2 };
    case fe.Bottom:
      return { x: i + s / 2, y: r + l };
    case fe.Left:
      return { x: i, y: r + l / 2 };
  }
}
function la(e, t) {
  return e && (t ? e.find((n) => n.id === t) : e[0]) || null;
}
function Jm({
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
  const c = xc({
    x: (0 - a.x) / a.zoom,
    y: (0 - a.y) / a.zoom,
    width: s / a.zoom,
    height: l / a.zoom
  }), f = Math.max(0, Math.min(c.x2, u.x2) - Math.max(c.x, u.x)), g = Math.max(0, Math.min(c.y2, u.y2) - Math.max(c.y, u.y));
  return Math.ceil(f * g) > 0;
}
function Qm(e, t, n = !1) {
  const o = typeof e.zIndex == "number";
  let i = o ? e.zIndex : 0;
  const r = t(e.source), s = t(e.target);
  return !r || !s ? 0 : (n && (i = o ? e.zIndex : Math.max(r.computedPosition.z || 0, s.computedPosition.z || 0)), i);
}
var je = /* @__PURE__ */ ((e) => (e.MISSING_STYLES = "MISSING_STYLES", e.MISSING_VIEWPORT_DIMENSIONS = "MISSING_VIEWPORT_DIMENSIONS", e.NODE_INVALID = "NODE_INVALID", e.NODE_NOT_FOUND = "NODE_NOT_FOUND", e.NODE_MISSING_PARENT = "NODE_MISSING_PARENT", e.NODE_TYPE_MISSING = "NODE_TYPE_MISSING", e.NODE_EXTENT_INVALID = "NODE_EXTENT_INVALID", e.EDGE_INVALID = "EDGE_INVALID", e.EDGE_NOT_FOUND = "EDGE_NOT_FOUND", e.EDGE_SOURCE_MISSING = "EDGE_SOURCE_MISSING", e.EDGE_TARGET_MISSING = "EDGE_TARGET_MISSING", e.EDGE_TYPE_MISSING = "EDGE_TYPE_MISSING", e.EDGE_SOURCE_TARGET_SAME = "EDGE_SOURCE_TARGET_SAME", e.EDGE_SOURCE_TARGET_MISSING = "EDGE_SOURCE_TARGET_MISSING", e.EDGE_ORPHANED = "EDGE_ORPHANED", e.USEVUEFLOW_OPTIONS = "USEVUEFLOW_OPTIONS", e))(je || {});
const aa = {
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
class et extends Error {
  constructor(t, ...n) {
    var o;
    super((o = aa[t]) == null ? void 0 : o.call(aa, ...n)), this.name = "VueFlowError", this.code = t, this.args = n;
  }
}
function Os(e) {
  return "clientX" in e;
}
function ey(e) {
  return "sourceEvent" in e;
}
function Ot(e, t) {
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
function ty(e) {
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
const ny = () => !0;
function $r(e) {
  e?.classList.remove("valid", "connecting", "vue-flow__handle-valid", "vue-flow__handle-connecting");
}
function oy(e, t, n) {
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
const iy = 250;
function ry(e, t, n, o) {
  var i, r;
  let s = [], l = Number.POSITIVE_INFINITY;
  const a = oy(e, n, t + iy);
  for (const u of a) {
    const c = [...((i = u.handleBounds) == null ? void 0 : i.source) ?? [], ...((r = u.handleBounds) == null ? void 0 : r.target) ?? []];
    for (const f of c) {
      if (o.nodeId === f.nodeId && o.type === f.type && o.id === f.id)
        continue;
      const { x: g, y } = no(u, f, f.position, !0), k = Math.sqrt((g - e.x) ** 2 + (y - e.y) ** 2);
      k > t || (k < l ? (s = [{ ...f, x: g, y }], l = k) : k === l && s.push({ ...f, x: g, y }));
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
function ua(e, {
  handle: t,
  connectionMode: n,
  fromNodeId: o,
  fromHandleId: i,
  fromType: r,
  doc: s,
  lib: l,
  flowId: a,
  isValidConnection: u = ny
}, c, f, g, y) {
  const k = r === "target", E = t ? s.querySelector(`.${l}-flow__handle[data-id="${a}-${t?.nodeId}-${t?.id}-${t?.type}"]`) : null, { x: M, y: $ } = Ot(e), V = s.elementFromPoint(M, $), S = V?.classList.contains(`${l}-flow__handle`) ? V : E, N = {
    handleDomNode: S,
    isValid: !1,
    connection: null,
    toHandle: null
  };
  if (S) {
    const Y = Mc(void 0, S), Z = S.getAttribute("data-nodeid"), q = S.getAttribute("data-handleid"), X = S.classList.contains("connectable"), oe = S.classList.contains("connectableend");
    if (!Z || !Y)
      return N;
    const J = {
      source: k ? Z : o,
      sourceHandle: k ? q : i,
      target: k ? o : Z,
      targetHandle: k ? i : q
    };
    N.connection = J;
    const P = X && oe && (n === pn.Strict ? k && Y === "source" || !k && Y === "target" : Z !== o || q !== i);
    N.isValid = P && u(J, {
      nodes: f,
      edges: c,
      sourceNode: g(J.source),
      targetNode: g(J.target)
    }), N.toHandle = Ic(Z, Y, q, y, n, !0);
  }
  return N;
}
function Mc(e, t) {
  return e || (t?.classList.contains("target") ? "target" : t?.classList.contains("source") ? "source" : null);
}
function sy(e, t) {
  let n = null;
  return t ? n = "valid" : e && !t && (n = "invalid"), n;
}
function ly(e, t) {
  let n = null;
  return t ? n = !0 : e && !t && (n = !1), n;
}
function Ic(e, t, n, o, i, r = !1) {
  var s, l, a;
  const u = o.get(e);
  if (!u)
    return null;
  const c = i === pn.Strict ? (s = u.handleBounds) == null ? void 0 : s[t] : [...((l = u.handleBounds) == null ? void 0 : l.source) ?? [], ...((a = u.handleBounds) == null ? void 0 : a.target) ?? []], f = (n ? c?.find((g) => g.id === n) : c?.[0]) ?? null;
  return f && r ? { ...f, ...no(u, f, f.position, !0) } : f;
}
const is = {
  [fe.Left]: fe.Right,
  [fe.Right]: fe.Left,
  [fe.Top]: fe.Bottom,
  [fe.Bottom]: fe.Top
}, ay = ["production", "prod"];
function Ko(e, ...t) {
  $c() && console.warn(`[Vue Flow]: ${e}`, ...t);
}
function $c() {
  return !ay.includes("production");
}
function ca(e, t, n, o, i) {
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
  i.value = !1, e.selected ? (r || e.selected && t) && (o([e]), bt(() => {
    s.blur();
  })) : n([e]);
}
function Ke(e) {
  return typeof se(e) < "u";
}
function uy(e, t, n, o) {
  if (!e || !e.source || !e.target)
    return n(new et(je.EDGE_INVALID, e?.id ?? "[ID UNKNOWN]")), !1;
  let i;
  return gn(e) ? i = e : i = {
    ...e,
    id: bc(e)
  }, i = _c(i, void 0, o), Fm(i, t) ? !1 : i;
}
function cy(e, t, n, o, i) {
  if (!t.source || !t.target)
    return i(new et(je.EDGE_INVALID, e.id)), !1;
  if (!n)
    return i(new et(je.EDGE_NOT_FOUND, e.id)), !1;
  const { id: r, ...s } = e;
  return {
    ...s,
    id: o ? bc(t) : r,
    source: t.source,
    target: t.target,
    sourceHandle: t.sourceHandle,
    targetHandle: t.targetHandle
  };
}
function da(e, t, n) {
  const o = {}, i = [];
  for (let r = 0; r < e.length; ++r) {
    const s = e[r];
    if (!Mn(s)) {
      n(
        new et(je.NODE_INVALID, s?.id) || `[ID UNKNOWN|INDEX ${r}]`
      );
      continue;
    }
    const l = zm(s, t(s.id), s.parentNode);
    s.parentNode && (o[s.parentNode] = !0), i[r] = l;
  }
  for (const r of i) {
    const s = t(r.parentNode) || i.find((l) => l.id === r.parentNode);
    r.parentNode && !s && n(new et(je.NODE_MISSING_PARENT, r.id, r.parentNode)), (r.parentNode || o[r.id]) && (o[r.id] && (r.isParent = !0), s && (s.isParent = !0));
  }
  return i;
}
function fa(e, t, n, o, i, r) {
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
    fa("source", a, c, e, i, s), fa("target", a, u, e, r, l);
  }
}
function ha(e, t) {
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
    const c = gn(u) ? u : uy(u, l, i, r);
    if (!c)
      continue;
    const f = n(c.source), g = n(c.target);
    if (!f || !g) {
      i(new et(je.EDGE_SOURCE_TARGET_MISSING, c.id, c.source, c.target));
      continue;
    }
    if (!f) {
      i(new et(je.EDGE_SOURCE_MISSING, c.id, c.source));
      continue;
    }
    if (!g) {
      i(new et(je.EDGE_TARGET_MISSING, c.id, c.target));
      continue;
    }
    if (t && !t(c, {
      edges: l,
      nodes: s,
      sourceNode: f,
      targetNode: g
    })) {
      i(new et(je.EDGE_INVALID, c.id));
      continue;
    }
    const y = o(c.id);
    a.push({
      ..._c(c, y, r),
      sourceNode: f,
      targetNode: g
    });
  }
  return a;
}
const pa = /* @__PURE__ */ Symbol("vueFlow"), Pc = /* @__PURE__ */ Symbol("nodeId"), Ac = /* @__PURE__ */ Symbol("nodeRef"), dy = /* @__PURE__ */ Symbol("edgeId"), fy = /* @__PURE__ */ Symbol("edgeRef"), ur = /* @__PURE__ */ Symbol("slots");
function Dc(e) {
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
    nodesDraggable: f,
    panBy: g,
    findNode: y,
    multiSelectionActive: k,
    nodesSelectionActive: E,
    selectNodesOnDrag: M,
    removeSelectedElements: $,
    addSelectedNodes: V,
    updateNodePositions: S,
    emits: N
  } = Fe(), { onStart: Y, onDrag: Z, onStop: q, onClick: X, el: oe, disabled: J, id: W, selectable: P, dragHandle: ce } = e, T = fn(!1);
  let G = [], A, L = null, F = { x: void 0, y: void 0 }, Q = { x: 0, y: 0 }, ee = null, ie = !1, le = !1, we = 0, Se = !1;
  const ae = gy(), re = ({ x: p, y: x }) => {
    F = { x: p, y: x };
    let h = !1;
    if (G = G.map((d) => {
      const m = { x: p - d.distance.x, y: x - d.distance.y }, { computedPosition: _ } = Ds(
        d,
        n.value ? ar(m, o.value) : m,
        N.error,
        s.value,
        d.parentNode ? y(d.parentNode) : void 0
      );
      return h = h || d.position.x !== _.x || d.position.y !== _.y, d.position = _, d;
    }), le = le || h, !!h && (S(G, !0, !0), T.value = !0, ee)) {
      const [d, m] = Ir({
        id: W,
        dragItems: G,
        findNode: y
      });
      Z({ event: ee, node: d, nodes: m });
    }
  }, de = () => {
    if (!L)
      return;
    const [p, x] = kc(Q, L, c.value);
    if (p !== 0 || x !== 0) {
      const h = {
        x: (F.x ?? 0) - p / a.value.zoom,
        y: (F.y ?? 0) - x / a.value.zoom
      };
      g({ x: p, y: x }) && re(h);
    }
    we = requestAnimationFrame(de);
  }, Ne = (p, x) => {
    ie = !0;
    const h = y(W);
    !M.value && !k.value && h && (h.selected || $()), h && ke(P) && M.value && rs(
      h,
      k.value,
      V,
      $,
      E,
      !1,
      x
    );
    const d = ae(p.sourceEvent);
    if (F = d, G = Km(r.value, f.value, d, W), G.length) {
      const [m, _] = Ir({
        id: W,
        dragItems: G,
        findNode: y
      });
      Y({ event: p.sourceEvent, node: m, nodes: _ });
    }
  }, Ie = (p, x) => {
    var h;
    p.sourceEvent.type === "touchmove" && p.sourceEvent.touches.length > 1 || (le = !1, l.value === 0 && Ne(p, x), F = ae(p.sourceEvent), L = ((h = t.value) == null ? void 0 : h.getBoundingClientRect()) || null, Q = Ot(p.sourceEvent, L));
  }, me = (p, x) => {
    const h = ae(p.sourceEvent);
    if (!Se && ie && u.value && (Se = !0, de()), !ie) {
      const d = h.xSnapped - (F.x ?? 0), m = h.ySnapped - (F.y ?? 0);
      Math.sqrt(d * d + m * m) > l.value && Ne(p, x);
    }
    (F.x !== h.xSnapped || F.y !== h.ySnapped) && G.length && ie && (ee = p.sourceEvent, Q = Ot(p.sourceEvent, L), re(h));
  }, ge = (p) => {
    let x = !1;
    if (!ie && !T.value && !k.value) {
      const h = p.sourceEvent, d = ae(h), m = d.xSnapped - (F.x ?? 0), _ = d.ySnapped - (F.y ?? 0), b = Math.sqrt(m * m + _ * _);
      b !== 0 && b <= l.value && (X?.(h), x = !0);
    }
    if (G.length && !x) {
      le && (S(G, !1, !1), le = !1);
      const [h, d] = Ir({
        id: W,
        dragItems: G,
        findNode: y
      });
      q({ event: p.sourceEvent, node: h, nodes: d });
    }
    G = [], T.value = !1, Se = !1, ie = !1, F = { x: void 0, y: void 0 }, cancelAnimationFrame(we);
  };
  return Te([() => ke(J), oe], ([p, x], h, d) => {
    if (x) {
      const m = St(x);
      p || (A = Bg().on("start", (_) => Ie(_, x)).on("drag", (_) => me(_, x)).on("end", (_) => ge(_)).filter((_) => {
        const b = _.target, O = ke(ce);
        return !_.button && (!i.value || !sa(b, `.${i.value}`, x) && (!O || sa(b, O, x)));
      }), m.call(A)), d(() => {
        m.on(".drag", null), A && (A.on("start", null), A.on("drag", null), A.on("end", null));
      });
    }
  }), T;
}
function hy() {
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
function py(e, t) {
  const n = hy();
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
function gy() {
  const { viewport: e, snapGrid: t, snapToGrid: n, vueFlowRef: o } = Fe();
  return (i) => {
    var r;
    const s = ((r = o.value) == null ? void 0 : r.getBoundingClientRect()) ?? { left: 0, top: 0 }, l = ey(i) ? i.sourceEvent : i, { x: a, y: u } = Ot(l, s), c = zo({ x: a, y: u }, e.value), { x: f, y: g } = n.value ? ar(c, t.value) : c;
    return {
      xSnapped: f,
      ySnapped: g,
      ...c
    };
  };
}
function ai() {
  return !0;
}
function Oc({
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
    connectOnClick: f,
    connectionClickStartHandle: g,
    nodesConnectable: y,
    autoPanOnConnect: k,
    autoPanSpeed: E,
    findNode: M,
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
  } = Fe();
  let W = null, P = !1, ce = null;
  function T(A) {
    var L;
    const F = ke(n) === "target", Q = Os(A), ee = ql(A.target), ie = A.currentTarget;
    if (ie && (Q && A.button === 0 || !Q)) {
      let le = function(U) {
        h = Ot(U, ge), re = ry(
          zo(h, Z.value, !1, [1, 1]),
          c.value,
          J.value,
          _
        ), d || (m(), d = !0);
        const H = ua(
          U,
          {
            handle: re,
            connectionMode: u.value,
            fromNodeId: ke(t),
            fromHandleId: ke(e),
            fromType: F ? "target" : "source",
            isValidConnection: ae,
            doc: ee,
            lib: "vue",
            flowId: l,
            nodeLookup: J.value
          },
          q.value,
          X.value,
          M,
          J.value
        );
        ce = H.handleDomNode, W = H.connection, P = ly(!!re, H.isValid);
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
        const te = re ?? H.toHandle;
        if (S(
          te && P ? Bo(
            {
              x: te.x,
              y: te.y
            },
            Z.value
          ) : h,
          te,
          sy(!!te, P)
        ), R = j, !re && !P && !ce)
          return $r(x);
        W && W.source !== W.target && ce && ($r(x), x = ce, ce.classList.add("connecting", "vue-flow__handle-connecting"), ce.classList.toggle("valid", !!P), ce.classList.toggle("vue-flow__handle-valid", !!P));
      }, we = function(U) {
        "touches" in U && U.touches.length > 0 || ((re || ce) && W && P && (r ? r(U, W) : Y.connect(W)), Y.connectEnd(U), i && s?.(U), $r(x), cancelAnimationFrame(de), N(U), d = !1, P = !1, W = null, ce = null, ee.removeEventListener("mousemove", le), ee.removeEventListener("mouseup", we), ee.removeEventListener("touchmove", le), ee.removeEventListener("touchend", we));
      };
      const Se = M(ke(t));
      let ae = ke(o) || oe.value || ai;
      !ae && Se && (ae = (F ? Se.isValidSourcePos : Se.isValidTargetPos) || ai);
      let re, de = 0;
      const { x: Ne, y: Ie } = Ot(A), me = Mc(ke(i), ie), ge = (L = a.value) == null ? void 0 : L.getBoundingClientRect();
      if (!ge || !me)
        return;
      const p = Ic(ke(t), me, ke(e), J.value, u.value);
      if (!p)
        return;
      let x, h = Ot(A, ge), d = !1;
      const m = () => {
        if (!k.value)
          return;
        const [U, H] = kc(h, ge, E.value);
        $({ x: U, y: H }), de = requestAnimationFrame(m);
      }, _ = {
        ...p,
        nodeId: ke(t),
        type: me,
        position: p.position
      }, b = J.value.get(ke(t)), B = {
        inProgress: !0,
        isValid: null,
        from: no(b, _, fe.Left, !0),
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
          nodeId: ke(t),
          id: ke(e),
          type: me,
          position: ie?.getAttribute("data-handlepos") || fe.Top,
          ...h
        },
        {
          x: Ne - ge.left,
          y: Ie - ge.top
        }
      ), Y.connectStart({ event: A, nodeId: ke(t), handleId: ke(e), handleType: me });
      let R = B;
      ee.addEventListener("mousemove", le), ee.addEventListener("mouseup", we), ee.addEventListener("touchmove", le), ee.addEventListener("touchend", we);
    }
  }
  function G(A) {
    var L, F;
    if (!f.value)
      return;
    const Q = ke(n) === "target";
    if (!g.value) {
      Y.clickConnectStart({ event: A, nodeId: ke(t), handleId: ke(e) }), V(
        {
          nodeId: ke(t),
          type: ke(n),
          id: ke(e),
          position: fe.Top,
          ...Ot(A)
        },
        void 0,
        !0
      );
      return;
    }
    let ee = ke(o) || oe.value || ai;
    const ie = M(ke(t));
    if (!ee && ie && (ee = (Q ? ie.isValidSourcePos : ie.isValidTargetPos) || ai), ie && (typeof ie.connectable > "u" ? y.value : ie.connectable) === !1)
      return;
    const le = ql(A.target), we = ua(
      A,
      {
        handle: {
          nodeId: ke(t),
          id: ke(e),
          type: ke(n),
          position: fe.Top,
          ...Ot(A)
        },
        connectionMode: u.value,
        fromNodeId: g.value.nodeId,
        fromHandleId: g.value.id ?? null,
        fromType: g.value.type,
        isValidConnection: ee,
        doc: le,
        lib: "vue",
        flowId: l,
        nodeLookup: J.value
      },
      q.value,
      X.value,
      M,
      J.value
    ), Se = ((L = we.connection) == null ? void 0 : L.source) === ((F = we.connection) == null ? void 0 : F.target);
    we.isValid && we.connection && !Se && Y.connect(we.connection), Y.clickConnectEnd(A), N(A, !0);
  }
  return {
    handlePointerDown: T,
    handleClick: G
  };
}
function vy() {
  return Vt(Pc, "");
}
function Rc(e) {
  const t = e ?? vy() ?? "", n = Vt(Ac, ye(null)), { findNode: o, edges: i, emits: r } = Fe(), s = o(t);
  return s || r.error(new et(je.NODE_NOT_FOUND, t)), {
    id: t,
    nodeEl: n,
    node: s,
    parentNode: ve(() => o(s.parentNode)),
    connectedEdges: ve(() => Cc([s], i.value))
  };
}
function my() {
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
function yy(e, t) {
  const n = my();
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
function Vc() {
  const { getSelectedNodes: e, nodeExtent: t, updateNodePositions: n, findNode: o, snapGrid: i, snapToGrid: r, nodesDraggable: s, emits: l } = Fe();
  return (a, u = !1) => {
    const c = r.value ? i.value[0] : 5, f = r.value ? i.value[1] : 5, g = u ? 4 : 1, y = a.x * c * g, k = a.y * f * g, E = [];
    for (const M of e.value)
      if (M.draggable || s && typeof M.draggable > "u") {
        const $ = { x: M.computedPosition.x + y, y: M.computedPosition.y + k }, { position: V } = Ds(
          M,
          $,
          l.error,
          t.value,
          M.parentNode ? o(M.parentNode) : void 0
        );
        E.push({
          id: M.id,
          position: V,
          from: M.position,
          distance: { x: a.x, y: a.y },
          dimensions: M.dimensions
        });
      }
    n(E, !0, !1);
  };
}
const ui = 0.1, _y = (e) => ((e *= 2) <= 1 ? e * e * e : (e -= 2) * e * e + 2) / 2;
function sn() {
  return Ko("Viewport not initialized yet."), Promise.resolve(!1);
}
const wy = {
  zoomIn: sn,
  zoomOut: sn,
  zoomTo: sn,
  fitView: sn,
  setCenter: sn,
  fitBounds: sn,
  project: (e) => e,
  screenToFlowCoordinate: (e) => e,
  flowToScreenCoordinate: (e) => e,
  setViewport: sn,
  setTransform: sn,
  getViewport: () => ({ x: 0, y: 0, zoom: 1 }),
  getTransform: () => ({ x: 0, y: 0, zoom: 1 }),
  viewportInitialized: !1
};
function by(e) {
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
      const { x: u, y: c } = yc({ x: -o, y: -i }, e.translateExtent), f = to.translate(-u, -c).scale(r);
      e.d3Selection && e.d3Zoom ? (a = e.d3Zoom) == null || a.interpolate(s?.interpolate === "linear" ? Eo : _i).transform(
        Dr(e.d3Selection, s?.duration, s?.ease, () => {
          l(!0);
        }),
        f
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
      for (const g of e.nodes)
        g.dimensions.width && g.dimensions.height && (i?.includeHiddenNodes || !g.hidden) && (!((r = i.nodes) != null && r.length) || (s = i.nodes) != null && s.length && i.nodes.includes(g.id)) && l.push(g);
      if (!l.length)
        return Promise.resolve(!1);
      const a = Sc(l), { x: u, y: c, zoom: f } = Jl(
        a,
        e.dimensions.width,
        e.dimensions.height,
        i.minZoom ?? e.minZoom,
        i.maxZoom ?? e.maxZoom,
        i.padding ?? ui
      );
      return n(u, c, f, i);
    },
    setCenter: (i, r, s) => {
      const l = typeof s?.zoom < "u" ? s.zoom : e.maxZoom, a = e.dimensions.width / 2 - i * l, u = e.dimensions.height / 2 - r * l;
      return n(a, u, l, s);
    },
    fitBounds: (i, r = { padding: ui }) => {
      const { x: s, y: l, zoom: a } = Jl(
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
  } : wy);
}
function Dr(e, t = 0, n = _y, o = () => {
}) {
  const i = typeof t == "number" && t > 0;
  return i || o(), i ? e.transition().duration(t).ease(n).on("end", o) : e;
}
function xy(e, t, n) {
  const o = Aa(!0);
  return o.run(() => {
    const i = () => {
      o.run(() => {
        let E, M, $ = !!(n.nodes.value.length || n.edges.value.length);
        E = Vn([e.modelValue, () => {
          var V, S;
          return (S = (V = e.modelValue) == null ? void 0 : V.value) == null ? void 0 : S.length;
        }], ([V]) => {
          V && Array.isArray(V) && (M?.pause(), n.setElements(V), !M && !$ && V.length ? $ = !0 : M?.resume());
        }), M = Vn(
          [n.nodes, n.edges, () => n.edges.value.length, () => n.nodes.value.length],
          ([V, S]) => {
            var N;
            (N = e.modelValue) != null && N.value && Array.isArray(e.modelValue.value) && (E?.pause(), e.modelValue.value = [...V, ...S], bt(() => {
              E?.resume();
            }));
          },
          { immediate: $ }
        ), hi(() => {
          E?.stop(), M?.stop();
        });
      });
    }, r = () => {
      o.run(() => {
        let E, M, $ = !!n.nodes.value.length;
        E = Vn([e.nodes, () => {
          var V, S;
          return (S = (V = e.nodes) == null ? void 0 : V.value) == null ? void 0 : S.length;
        }], ([V]) => {
          V && Array.isArray(V) && (M?.pause(), n.setNodes(V), !M && !$ && V.length ? $ = !0 : M?.resume());
        }), M = Vn(
          [n.nodes, () => n.nodes.value.length],
          ([V]) => {
            var S;
            (S = e.nodes) != null && S.value && Array.isArray(e.nodes.value) && (E?.pause(), e.nodes.value = [...V], bt(() => {
              E?.resume();
            }));
          },
          { immediate: $ }
        ), hi(() => {
          E?.stop(), M?.stop();
        });
      });
    }, s = () => {
      o.run(() => {
        let E, M, $ = !!n.edges.value.length;
        E = Vn([e.edges, () => {
          var V, S;
          return (S = (V = e.edges) == null ? void 0 : V.value) == null ? void 0 : S.length;
        }], ([V]) => {
          V && Array.isArray(V) && (M?.pause(), n.setEdges(V), !M && !$ && V.length ? $ = !0 : M?.resume());
        }), M = Vn(
          [n.edges, () => n.edges.value.length],
          ([V]) => {
            var S;
            (S = e.edges) != null && S.value && Array.isArray(e.edges.value) && (E?.pause(), e.edges.value = [...V], bt(() => {
              E?.resume();
            }));
          },
          { immediate: $ }
        ), hi(() => {
          E?.stop(), M?.stop();
        });
      });
    }, l = () => {
      o.run(() => {
        Te(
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
        Te(
          () => t.minZoom,
          () => {
            t.minZoom && Ke(t.minZoom) && n.setMinZoom(t.minZoom);
          },
          { immediate: !0 }
        );
      });
    }, u = () => {
      o.run(() => {
        Te(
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
        Te(
          () => t.nodeExtent,
          () => {
            t.nodeExtent && Ke(t.nodeExtent) && n.setNodeExtent(t.nodeExtent);
          },
          {
            immediate: !0
          }
        );
      });
    }, f = () => {
      o.run(() => {
        Te(
          () => t.applyDefault,
          () => {
            Ke(t.applyDefault) && (n.applyDefault.value = t.applyDefault);
          },
          {
            immediate: !0
          }
        );
      });
    }, g = () => {
      o.run(() => {
        const E = async (M) => {
          let $ = M;
          typeof t.autoConnect == "function" && ($ = await t.autoConnect(M)), $ !== !1 && n.addEdges([$]);
        };
        Te(
          () => t.autoConnect,
          () => {
            Ke(t.autoConnect) && (n.autoConnect.value = t.autoConnect);
          },
          { immediate: !0 }
        ), Te(
          n.autoConnect,
          (M, $, V) => {
            M ? n.onConnect(E) : n.hooks.value.connect.off(E), V(() => {
              n.hooks.value.connect.off(E);
            });
          },
          { immediate: !0 }
        );
      });
    }, y = () => {
      const E = [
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
      for (const M of Object.keys(t)) {
        const $ = M;
        if (!E.includes($)) {
          const V = Ve(() => t[$]), S = n[$];
          Xe(S) && o.run(() => {
            Te(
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
    i(), r(), s(), a(), l(), u(), c(), f(), g(), y();
  }), () => o.stop();
}
function Sy() {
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
function Ey(e, t) {
  const n = vn();
  au(() => {
    for (const [i, r] of Object.entries(t.value)) {
      const s = (l) => {
        e(i, l);
      };
      r.setEmitter(s), Ao(r.removeEmitter), r.setHasEmitListeners(() => o(i)), Ao(r.removeHasEmitListeners);
    }
  });
  function o(i) {
    var r;
    const s = Cy(i);
    return !!((r = n?.vnode.props) == null ? void 0 : r[s]);
  }
}
function Cy(e) {
  const [t, ...n] = e.split(":");
  return `on${t.replace(/(?:^|-)(\w)/g, (i, r) => r.toUpperCase())}${n.length ? `:${n.join(":")}` : ""}`;
}
function Bc() {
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
      type: En.Bezier,
      style: {}
    },
    connectionMode: pn.Loose,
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
    hooks: Sy(),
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
const Ny = [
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
function ky(e, t, n) {
  const o = by(e), i = (h) => {
    const d = h ?? [];
    e.hooks.updateNodeInternals.trigger(d);
  }, r = (h) => Lm(h, e.nodes, e.edges), s = (h) => Hm(h, e.nodes, e.edges), l = (h) => Cc(h, e.edges), a = ({ id: h, type: d, nodeId: m }) => {
    var _;
    const b = h ? `-${d}-${h}` : `-${d}`;
    return Array.from(((_ = e.connectionLookup.get(`${m}${b}`)) == null ? void 0 : _.values()) ?? []);
  }, u = (h) => {
    if (h)
      return t.value.get(h);
  }, c = (h) => {
    if (h)
      return n.value.get(h);
  }, f = (h, d, m) => {
    var _, b;
    const O = [];
    for (const B of h) {
      const R = {
        id: B.id,
        type: "position",
        dragging: m,
        from: B.from
      };
      if (d && (R.position = B.position, B.parentNode)) {
        const U = u(B.parentNode);
        R.position = {
          x: R.position.x - (((_ = U?.computedPosition) == null ? void 0 : _.x) ?? 0),
          y: R.position.y - (((b = U?.computedPosition) == null ? void 0 : b.y) ?? 0)
        };
      }
      O.push(R);
    }
    O?.length && e.hooks.nodesChange.trigger(O);
  }, g = (h) => {
    if (!e.vueFlowRef)
      return;
    const d = e.vueFlowRef.querySelector(".vue-flow__transformationpane");
    if (!d)
      return;
    const m = window.getComputedStyle(d), { m22: _ } = new window.DOMMatrixReadOnly(m.transform), b = [];
    for (const O of h) {
      const B = O, R = u(B.id);
      if (R) {
        const U = lr(B.nodeElement);
        if (!!(U.width && U.height && (R.dimensions.width !== U.width || R.dimensions.height !== U.height || B.forceUpdate))) {
          const j = B.nodeElement.getBoundingClientRect();
          R.dimensions = U, R.handleBounds.source = ca("source", B.nodeElement, j, _, R.id), R.handleBounds.target = ca("target", B.nodeElement, j, _, R.id), b.push({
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
  }, y = (h, d) => {
    const m = /* @__PURE__ */ new Set(), _ = /* @__PURE__ */ new Set();
    for (const B of h)
      Mn(B) ? m.add(B.id) : gn(B) && _.add(B.id);
    const b = cn(t.value, m, !0), O = cn(n.value, _);
    if (e.multiSelectionActive) {
      for (const B of m)
        b.push(ln(B, d));
      for (const B of _)
        O.push(ln(B, d));
    }
    b.length && e.hooks.nodesChange.trigger(b), O.length && e.hooks.edgesChange.trigger(O);
  }, k = (h) => {
    if (e.multiSelectionActive) {
      const d = h.map((m) => ln(m.id, !0));
      e.hooks.nodesChange.trigger(d);
      return;
    }
    e.hooks.nodesChange.trigger(cn(t.value, new Set(h.map((d) => d.id)), !0)), e.hooks.edgesChange.trigger(cn(n.value));
  }, E = (h) => {
    if (e.multiSelectionActive) {
      const d = h.map((m) => ln(m.id, !0));
      e.hooks.edgesChange.trigger(d);
      return;
    }
    e.hooks.edgesChange.trigger(cn(n.value, new Set(h.map((d) => d.id)))), e.hooks.nodesChange.trigger(cn(t.value, /* @__PURE__ */ new Set(), !0));
  }, M = (h) => {
    y(h, !0);
  }, $ = (h) => {
    const m = (h || e.nodes).map((_) => (_.selected = !1, ln(_.id, !1)));
    e.hooks.nodesChange.trigger(m);
  }, V = (h) => {
    const m = (h || e.edges).map((_) => (_.selected = !1, ln(_.id, !1)));
    e.hooks.edgesChange.trigger(m);
  }, S = (h) => {
    if (!h || !h.length)
      return y([], !1);
    const d = h.reduce(
      (m, _) => {
        const b = ln(_.id, !1);
        return Mn(_) ? m.nodes.push(b) : m.edges.push(b), m;
      },
      { nodes: [], edges: [] }
    );
    d.nodes.length && e.hooks.nodesChange.trigger(d.nodes), d.edges.length && e.hooks.edgesChange.trigger(d.edges);
  }, N = (h) => {
    var d;
    (d = e.d3Zoom) == null || d.scaleExtent([h, e.maxZoom]), e.minZoom = h;
  }, Y = (h) => {
    var d;
    (d = e.d3Zoom) == null || d.scaleExtent([e.minZoom, h]), e.maxZoom = h;
  }, Z = (h) => {
    var d;
    (d = e.d3Zoom) == null || d.translateExtent(h), e.translateExtent = h;
  }, q = (h) => {
    e.nodeExtent = h, i();
  }, X = (h) => {
    var d;
    (d = e.d3Zoom) == null || d.clickDistance(h);
  }, oe = (h) => {
    e.nodesDraggable = h, e.nodesConnectable = h, e.elementsSelectable = h;
  }, J = (h) => {
    const d = h instanceof Function ? h(e.nodes) : h;
    !e.initialized && !d.length || (e.nodes = da(d, u, e.hooks.error.trigger));
  }, W = (h) => {
    const d = h instanceof Function ? h(e.edges) : h;
    if (!e.initialized && !d.length)
      return;
    const m = Ar(
      d,
      e.isValidConnection,
      u,
      c,
      e.hooks.error.trigger,
      e.defaultEdgeOptions,
      e.nodes,
      e.edges
    );
    Pr(e.connectionLookup, n.value, m), e.edges = m;
  }, P = (h) => {
    const d = h instanceof Function ? h([...e.nodes, ...e.edges]) : h;
    !e.initialized && !d.length || (J(d.filter(Mn)), W(d.filter(gn)));
  }, ce = (h) => {
    let d = h instanceof Function ? h(e.nodes) : h;
    d = Array.isArray(d) ? d : [d];
    const m = da(d, u, e.hooks.error.trigger), _ = [];
    for (const b of m)
      _.push(na(b));
    _.length && e.hooks.nodesChange.trigger(_);
  }, T = (h) => {
    let d = h instanceof Function ? h(e.edges) : h;
    d = Array.isArray(d) ? d : [d];
    const m = Ar(
      d,
      e.isValidConnection,
      u,
      c,
      e.hooks.error.trigger,
      e.defaultEdgeOptions,
      e.nodes,
      e.edges
    ), _ = [];
    for (const b of m)
      _.push(na(b));
    _.length && e.hooks.edgesChange.trigger(_);
  }, G = (h, d = !0, m = !1) => {
    const _ = h instanceof Function ? h(e.nodes) : h, b = Array.isArray(_) ? _ : [_], O = [], B = [];
    function R(H) {
      const j = l(H);
      for (const te of j)
        (!Ke(te.deletable) || te.deletable) && B.push(ia(te.id, te.source, te.target, te.sourceHandle, te.targetHandle));
    }
    function U(H) {
      const j = [];
      for (const te of e.nodes)
        te.parentNode === H && j.push(te);
      if (j.length) {
        for (const te of j)
          O.push(oa(te.id));
        d && R(j);
        for (const te of j)
          U(te.id);
      }
    }
    for (const H of b) {
      const j = typeof H == "string" ? u(H) : H;
      j && (Ke(j.deletable) && !j.deletable || (O.push(oa(j.id)), d && R([j]), m && U(j.id)));
    }
    B.length && e.hooks.edgesChange.trigger(B), O.length && e.hooks.nodesChange.trigger(O);
  }, A = (h) => {
    const d = h instanceof Function ? h(e.edges) : h, m = Array.isArray(d) ? d : [d], _ = [];
    for (const b of m) {
      const O = typeof b == "string" ? c(b) : b;
      O && (Ke(O.deletable) && !O.deletable || _.push(
        ia(
          typeof b == "string" ? b : b.id,
          O.source,
          O.target,
          O.sourceHandle,
          O.targetHandle
        )
      ));
    }
    e.hooks.edgesChange.trigger(_);
  }, L = (h, d, m = !0) => {
    const _ = c(h.id);
    if (!_)
      return !1;
    const b = e.edges.indexOf(_), O = cy(h, d, _, m, e.hooks.error.trigger);
    if (O) {
      const [B] = Ar(
        [O],
        e.isValidConnection,
        u,
        c,
        e.hooks.error.trigger,
        e.defaultEdgeOptions,
        e.nodes,
        e.edges
      );
      return e.edges = e.edges.map((R, U) => U === b ? B : R), Pr(e.connectionLookup, n.value, [B]), B;
    }
    return !1;
  }, F = (h, d, m = { replace: !1 }) => {
    const _ = c(h);
    if (!_)
      return;
    const b = typeof d == "function" ? d(_) : d;
    _.data = m.replace ? b : { ..._.data, ...b };
  }, Q = (h) => ta(h, e.nodes), ee = (h) => {
    const d = ta(h, e.edges);
    return Pr(e.connectionLookup, n.value, d), d;
  }, ie = (h, d, m = { replace: !1 }) => {
    const _ = u(h);
    if (!_)
      return;
    const b = typeof d == "function" ? d(_) : d;
    m.replace ? e.nodes.splice(e.nodes.indexOf(_), 1, b) : Object.assign(_, b);
  }, le = (h, d, m = { replace: !1 }) => {
    const _ = u(h);
    if (!_)
      return;
    const b = typeof d == "function" ? d(_) : d;
    _.data = m.replace ? b : { ..._.data, ...b };
  }, we = (h, d, m = !1) => {
    m ? e.connectionClickStartHandle = h : e.connectionStartHandle = h, e.connectionEndHandle = null, e.connectionStatus = null, d && (e.connectionPosition = d);
  }, Se = (h, d = null, m = null) => {
    e.connectionStartHandle && (e.connectionPosition = h, e.connectionEndHandle = d, e.connectionStatus = m);
  }, ae = (h, d) => {
    e.connectionPosition = { x: Number.NaN, y: Number.NaN }, e.connectionEndHandle = null, e.connectionStatus = null, d ? e.connectionClickStartHandle = null : e.connectionStartHandle = null;
  }, re = (h) => {
    const d = Bm(h), m = d ? null : go(h) ? h : u(h.id);
    return !d && !m ? [null, null, d] : [d ? h : Hi(m), m, d];
  }, de = (h, d = !0, m = e.nodes) => {
    const [_, b, O] = re(h);
    if (!_)
      return [];
    const B = [];
    for (const R of m || e.nodes) {
      if (!O && (R.id === b.id || !R.computedPosition))
        continue;
      const U = Hi(R), H = Li(U, _);
      (d && H > 0 || H >= U.width * U.height || H >= Number(_.width) * Number(_.height)) && B.push(R);
    }
    return B;
  }, Ne = (h, d, m = !0) => {
    const [_] = re(h);
    if (!_)
      return !1;
    const b = Li(_, d);
    return m && b > 0 || b >= Number(_.width) * Number(_.height);
  }, Ie = (h) => {
    const { viewport: d, dimensions: m, d3Zoom: _, d3Selection: b, translateExtent: O } = e;
    if (!_ || !b || !h.x && !h.y)
      return !1;
    const B = to.translate(d.x + h.x, d.y + h.y).scale(d.zoom), R = [
      [0, 0],
      [m.width, m.height]
    ], U = _.constrain()(B, R, O), H = e.viewport.x !== U.x || e.viewport.y !== U.y || e.viewport.zoom !== U.k;
    return _.transform(b, U), H;
  }, me = (h) => {
    const d = h instanceof Function ? h(e) : h, m = [
      "d3Zoom",
      "d3Selection",
      "d3ZoomHandler",
      "viewportRef",
      "vueFlowRef",
      "dimensions",
      "hooks"
    ];
    Ke(d.defaultEdgeOptions) && (e.defaultEdgeOptions = d.defaultEdgeOptions);
    const _ = d.modelValue || d.nodes || d.edges ? [] : void 0;
    _ && (d.modelValue && _.push(...d.modelValue), d.nodes && _.push(...d.nodes), d.edges && _.push(...d.edges), P(_));
    const b = () => {
      Ke(d.maxZoom) && Y(d.maxZoom), Ke(d.minZoom) && N(d.minZoom), Ke(d.translateExtent) && Z(d.translateExtent);
    };
    for (const O of Object.keys(d)) {
      const B = O, R = d[B];
      ![...Ny, ...m].includes(B) && Ke(R) && (e[B] = R);
    }
    Xr(() => e.d3Zoom).not.toBeNull().then(b), e.initialized || (e.initialized = !0);
  };
  return {
    updateNodePositions: f,
    updateNodeDimensions: g,
    setElements: P,
    setNodes: J,
    setEdges: W,
    addNodes: ce,
    addEdges: T,
    removeNodes: G,
    removeEdges: A,
    findNode: u,
    findEdge: c,
    updateEdge: L,
    updateEdgeData: F,
    updateNode: ie,
    updateNodeData: le,
    applyEdgeChanges: ee,
    applyNodeChanges: Q,
    addSelectedElements: M,
    addSelectedNodes: k,
    addSelectedEdges: E,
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
    isNodeIntersecting: Ne,
    panBy: Ie,
    fitView: (h) => o.value.fitView(h),
    zoomIn: (h) => o.value.zoomIn(h),
    zoomOut: (h) => o.value.zoomOut(h),
    zoomTo: (h, d) => o.value.zoomTo(h, d),
    setViewport: (h, d) => o.value.setViewport(h, d),
    setTransform: (h, d) => o.value.setTransform(h, d),
    getViewport: () => o.value.getViewport(),
    getTransform: () => o.value.getTransform(),
    setCenter: (h, d, m) => o.value.setCenter(h, d, m),
    fitBounds: (h, d) => o.value.fitBounds(h, d),
    project: (h) => o.value.project(h),
    screenToFlowCoordinate: (h) => o.value.screenToFlowCoordinate(h),
    flowToScreenCoordinate: (h) => o.value.flowToScreenCoordinate(h),
    toObject: () => {
      const h = [], d = [];
      for (const m of e.nodes) {
        const {
          computedPosition: _,
          handleBounds: b,
          selected: O,
          dimensions: B,
          isParent: R,
          resizing: U,
          dragging: H,
          events: j,
          ...te
        } = m;
        h.push(te);
      }
      for (const m of e.edges) {
        const { selected: _, sourceNode: b, targetNode: O, events: B, ...R } = m;
        d.push(R);
      }
      return JSON.parse(
        JSON.stringify({
          nodes: h,
          edges: d,
          position: [e.viewport.x, e.viewport.y],
          zoom: e.viewport.zoom,
          viewport: e.viewport
        })
      );
    },
    fromObject: (h) => new Promise((d) => {
      const { nodes: m, edges: _, position: b, zoom: O, viewport: B } = h;
      m && J(m), _ && W(_);
      const [R, U] = B?.x && B?.y ? [B.x, B.y] : b ?? [null, null];
      if (R && U) {
        const H = B?.zoom || O || e.viewport.zoom;
        return Xr(() => o.value.viewportInitialized).toBe(!0).then(() => {
          o.value.setViewport({
            x: R,
            y: U,
            zoom: H
          }).then(() => {
            d(!0);
          });
        });
      } else
        d(!0);
    }),
    updateNodeInternals: i,
    viewportHelper: o,
    $reset: () => {
      const h = Bc();
      if (e.edges = [], e.nodes = [], e.d3Zoom && e.d3Selection) {
        const d = to.translate(h.defaultViewport.x ?? 0, h.defaultViewport.y ?? 0).scale(An(h.defaultViewport.zoom ?? 1, h.minZoom, h.maxZoom)), m = e.viewportRef.getBoundingClientRect(), _ = [
          [0, 0],
          [m.width, m.height]
        ], b = e.d3Zoom.constrain()(d, _, h.translateExtent);
        e.d3Zoom.transform(e.d3Selection, b);
      }
      me(h);
    },
    $destroy: () => {
    }
  };
}
const Ty = ["data-id", "data-handleid", "data-nodeid", "data-handlepos"], My = {
  name: "Handle",
  compatConfig: { MODE: 3 }
}, oo = /* @__PURE__ */ Le({
  ...My,
  props: {
    id: { default: null },
    type: {},
    position: { default: () => fe.Top },
    isValidConnection: { type: Function },
    connectable: { type: [Boolean, Number, String, Function], default: void 0 },
    connectableStart: { type: Boolean, default: !0 },
    connectableEnd: { type: Boolean, default: !0 }
  },
  setup(e, { expose: t }) {
    const n = Ef(e, ["position", "connectable", "connectableStart", "connectableEnd", "id"]), o = Ve(() => n.type ?? "source"), i = Ve(() => n.isValidConnection ?? null), {
      id: r,
      connectionStartHandle: s,
      connectionClickStartHandle: l,
      connectionEndHandle: a,
      vueFlowRef: u,
      nodesConnectable: c,
      noDragClassName: f,
      noPanClassName: g
    } = Fe(), { id: y, node: k, nodeEl: E, connectedEdges: M } = Rc(), $ = ye(), V = Ve(() => typeof e.connectableStart < "u" ? e.connectableStart : !0), S = Ve(() => typeof e.connectableEnd < "u" ? e.connectableEnd : !0), N = Ve(
      () => {
        var W, P, ce, T, G, A;
        return ((W = s.value) == null ? void 0 : W.nodeId) === y && ((P = s.value) == null ? void 0 : P.id) === e.id && ((ce = s.value) == null ? void 0 : ce.type) === o.value || ((T = a.value) == null ? void 0 : T.nodeId) === y && ((G = a.value) == null ? void 0 : G.id) === e.id && ((A = a.value) == null ? void 0 : A.type) === o.value;
      }
    ), Y = Ve(
      () => {
        var W, P, ce;
        return ((W = l.value) == null ? void 0 : W.nodeId) === y && ((P = l.value) == null ? void 0 : P.id) === e.id && ((ce = l.value) == null ? void 0 : ce.type) === o.value;
      }
    ), { handlePointerDown: Z, handleClick: q } = Oc({
      nodeId: y,
      handleId: e.id,
      isValidConnection: i,
      type: o
    }), X = ve(() => typeof e.connectable == "string" && e.connectable === "single" ? !M.value.some((W) => {
      const P = W[`${o.value}Handle`];
      return W[o.value] !== y ? !1 : P ? P === e.id : !0;
    }) : typeof e.connectable == "number" ? M.value.filter((W) => {
      const P = W[`${o.value}Handle`];
      return W[o.value] !== y ? !1 : P ? P === e.id : !0;
    }).length < e.connectable : typeof e.connectable == "function" ? e.connectable(k, M.value) : Ke(e.connectable) ? e.connectable : c.value);
    Ht(() => {
      var W;
      if (!k.dimensions.width || !k.dimensions.height)
        return;
      const P = (W = k.handleBounds[o.value]) == null ? void 0 : W.find((Q) => Q.id === e.id);
      if (!u.value || P)
        return;
      const ce = u.value.querySelector(".vue-flow__transformationpane");
      if (!E.value || !$.value || !ce || !e.id)
        return;
      const T = E.value.getBoundingClientRect(), G = $.value.getBoundingClientRect(), A = window.getComputedStyle(ce), { m22: L } = new window.DOMMatrixReadOnly(A.transform), F = {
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
    }), (W, P) => (D(), z("div", {
      ref_key: "handle",
      ref: $,
      "data-id": `${se(r)}-${se(y)}-${e.id}-${o.value}`,
      "data-handleid": e.id,
      "data-nodeid": se(y),
      "data-handlepos": W.position,
      class: Qe(["vue-flow__handle", [
        `vue-flow__handle-${W.position}`,
        `vue-flow__handle-${e.id}`,
        se(f),
        se(g),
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
      Ge(W.$slots, "default", { id: W.id })
    ], 42, Ty));
  }
}), cr = function({
  sourcePosition: e = fe.Bottom,
  targetPosition: t = fe.Top,
  label: n,
  connectable: o = !0,
  isValidTargetPos: i,
  isValidSourcePos: r,
  data: s
}) {
  const l = s.label ?? n;
  return [
    Oe(oo, { type: "target", position: t, connectable: o, isValidConnection: i }),
    typeof l != "string" && l ? Oe(l) : Oe(pe, [l]),
    Oe(oo, { type: "source", position: e, connectable: o, isValidConnection: r })
  ];
};
cr.props = ["sourcePosition", "targetPosition", "label", "isValidTargetPos", "isValidSourcePos", "connectable", "data"];
cr.inheritAttrs = !1;
cr.compatConfig = { MODE: 3 };
const Iy = cr, dr = function({
  targetPosition: e = fe.Top,
  label: t,
  connectable: n = !0,
  isValidTargetPos: o,
  data: i
}) {
  const r = i.label ?? t;
  return [
    Oe(oo, { type: "target", position: e, connectable: n, isValidConnection: o }),
    typeof r != "string" && r ? Oe(r) : Oe(pe, [r])
  ];
};
dr.props = ["targetPosition", "label", "isValidTargetPos", "connectable", "data"];
dr.inheritAttrs = !1;
dr.compatConfig = { MODE: 3 };
const $y = dr, fr = function({
  sourcePosition: e = fe.Bottom,
  label: t,
  connectable: n = !0,
  isValidSourcePos: o,
  data: i
}) {
  const r = i.label ?? t;
  return [
    typeof r != "string" && r ? Oe(r) : Oe(pe, [r]),
    Oe(oo, { type: "source", position: e, connectable: n, isValidConnection: o })
  ];
};
fr.props = ["sourcePosition", "label", "isValidSourcePos", "connectable", "data"];
fr.inheritAttrs = !1;
fr.compatConfig = { MODE: 3 };
const Py = fr, Ay = ["transform"], Dy = ["width", "height", "x", "y", "rx", "ry"], Oy = ["y"], Ry = {
  name: "EdgeText",
  compatConfig: { MODE: 3 }
}, Vy = /* @__PURE__ */ Le({
  ...Ry,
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
    Ht(i), Te([() => e.x, () => e.y, n, () => e.label], i);
    function i() {
      if (!n.value)
        return;
      const r = n.value.getBBox();
      (r.width !== t.value.width || r.height !== t.value.height) && (t.value = r);
    }
    return (r, s) => (D(), z("g", {
      transform: o.value,
      class: "vue-flow__edge-textwrapper"
    }, [
      r.labelShowBg ? (D(), z("rect", {
        key: 0,
        class: "vue-flow__edge-textbg",
        width: `${t.value.width + 2 * r.labelBgPadding[0]}px`,
        height: `${t.value.height + 2 * r.labelBgPadding[1]}px`,
        x: -r.labelBgPadding[0],
        y: -r.labelBgPadding[1],
        style: it(r.labelBgStyle),
        rx: r.labelBgBorderRadius,
        ry: r.labelBgBorderRadius
      }, null, 12, Dy)) : he("", !0),
      C("text", Cs(r.$attrs, {
        ref_key: "el",
        ref: n,
        class: "vue-flow__edge-text",
        y: t.value.height / 2,
        dy: "0.3em",
        style: r.labelStyle
      }), [
        Ge(r.$slots, "default", {}, () => [
          typeof r.label != "string" ? (D(), We(Hn(r.label), { key: 0 })) : (D(), z(pe, { key: 1 }, [
            Re(ne(r.label), 1)
          ], 64))
        ])
      ], 16, Oy)
    ], 8, Ay));
  }
}), By = ["id", "d", "marker-end", "marker-start"], zy = ["d", "stroke-width"], Hy = {
  name: "BaseEdge",
  inheritAttrs: !1,
  compatConfig: { MODE: 3 }
}, jo = /* @__PURE__ */ Le({
  ...Hy,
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
    const n = ye(null), o = ye(null), i = ye(null), r = Sf();
    return t({
      pathEl: n,
      interactionEl: o,
      labelEl: i
    }), (s, l) => (D(), z(pe, null, [
      C("path", Cs(se(r), {
        id: s.id,
        ref_key: "pathEl",
        ref: n,
        d: s.path,
        class: "vue-flow__edge-path",
        "marker-end": s.markerEnd,
        "marker-start": s.markerStart
      }), null, 16, By),
      s.interactionWidth ? (D(), z("path", {
        key: 0,
        ref_key: "interactionEl",
        ref: o,
        fill: "none",
        d: s.path,
        "stroke-width": s.interactionWidth,
        "stroke-opacity": 0,
        class: "vue-flow__edge-interaction"
      }, null, 8, zy)) : he("", !0),
      s.label && s.labelX && s.labelY ? (D(), We(Vy, {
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
      }, null, 8, ["x", "y", "label", "label-show-bg", "label-bg-style", "label-bg-padding", "label-bg-border-radius", "label-style"])) : he("", !0)
    ], 64));
  }
});
function zc({
  sourceX: e,
  sourceY: t,
  targetX: n,
  targetY: o
}) {
  const i = Math.abs(n - e) / 2, r = n < e ? n + i : n - i, s = Math.abs(o - t) / 2, l = o < t ? o + s : o - s;
  return [r, l, i, s];
}
function Hc({
  sourceX: e,
  sourceY: t,
  targetX: n,
  targetY: o,
  sourceControlX: i,
  sourceControlY: r,
  targetControlX: s,
  targetControlY: l
}) {
  const a = e * 0.125 + i * 0.375 + s * 0.375 + n * 0.125, u = t * 0.125 + r * 0.375 + l * 0.375 + o * 0.125, c = Math.abs(a - e), f = Math.abs(u - t);
  return [a, u, c, f];
}
function ci(e, t) {
  return e >= 0 ? 0.5 * e : t * 25 * Math.sqrt(-e);
}
function ga({ pos: e, x1: t, y1: n, x2: o, y2: i, c: r }) {
  let s, l;
  switch (e) {
    case fe.Left:
      s = t - ci(t - o, r), l = n;
      break;
    case fe.Right:
      s = t + ci(o - t, r), l = n;
      break;
    case fe.Top:
      s = t, l = n - ci(n - i, r);
      break;
    case fe.Bottom:
      s = t, l = n + ci(i - n, r);
      break;
  }
  return [s, l];
}
function Rs(e) {
  const {
    sourceX: t,
    sourceY: n,
    sourcePosition: o = fe.Bottom,
    targetX: i,
    targetY: r,
    targetPosition: s = fe.Top,
    curvature: l = 0.25
  } = e, [a, u] = ga({
    pos: o,
    x1: t,
    y1: n,
    x2: i,
    y2: r,
    c: l
  }), [c, f] = ga({
    pos: s,
    x1: i,
    y1: r,
    x2: t,
    y2: n,
    c: l
  }), [g, y, k, E] = Hc({
    sourceX: t,
    sourceY: n,
    targetX: i,
    targetY: r,
    sourceControlX: a,
    sourceControlY: u,
    targetControlX: c,
    targetControlY: f
  });
  return [
    `M${t},${n} C${a},${u} ${c},${f} ${i},${r}`,
    g,
    y,
    k,
    E
  ];
}
function va({ pos: e, x1: t, y1: n, x2: o, y2: i }) {
  let r, s;
  switch (e) {
    case fe.Left:
    case fe.Right:
      r = 0.5 * (t + o), s = n;
      break;
    case fe.Top:
    case fe.Bottom:
      r = t, s = 0.5 * (n + i);
      break;
  }
  return [r, s];
}
function Lc(e) {
  const {
    sourceX: t,
    sourceY: n,
    sourcePosition: o = fe.Bottom,
    targetX: i,
    targetY: r,
    targetPosition: s = fe.Top
  } = e, [l, a] = va({
    pos: o,
    x1: t,
    y1: n,
    x2: i,
    y2: r
  }), [u, c] = va({
    pos: s,
    x1: i,
    y1: r,
    x2: t,
    y2: n
  }), [f, g, y, k] = Hc({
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
    f,
    g,
    y,
    k
  ];
}
const ma = {
  [fe.Left]: { x: -1, y: 0 },
  [fe.Right]: { x: 1, y: 0 },
  [fe.Top]: { x: 0, y: -1 },
  [fe.Bottom]: { x: 0, y: 1 }
};
function Ly({
  source: e,
  sourcePosition: t = fe.Bottom,
  target: n
}) {
  return t === fe.Left || t === fe.Right ? e.x < n.x ? { x: 1, y: 0 } : { x: -1, y: 0 } : e.y < n.y ? { x: 0, y: 1 } : { x: 0, y: -1 };
}
function ya(e, t) {
  return Math.sqrt((t.x - e.x) ** 2 + (t.y - e.y) ** 2);
}
function Fy({
  source: e,
  sourcePosition: t = fe.Bottom,
  target: n,
  targetPosition: o = fe.Top,
  center: i,
  offset: r
}) {
  const s = ma[t], l = ma[o], a = { x: e.x + s.x * r, y: e.y + s.y * r }, u = { x: n.x + l.x * r, y: n.y + l.y * r }, c = Ly({
    source: a,
    sourcePosition: t,
    target: u
  }), f = c.x !== 0 ? "x" : "y", g = c[f];
  let y, k, E;
  const M = { x: 0, y: 0 }, $ = { x: 0, y: 0 }, [V, S, N, Y] = zc({
    sourceX: e.x,
    sourceY: e.y,
    targetX: n.x,
    targetY: n.y
  });
  if (s[f] * l[f] === -1) {
    k = i.x ?? V, E = i.y ?? S;
    const q = [
      { x: k, y: a.y },
      { x: k, y: u.y }
    ], X = [
      { x: a.x, y: E },
      { x: u.x, y: E }
    ];
    s[f] === g ? y = f === "x" ? q : X : y = f === "x" ? X : q;
  } else {
    const q = [{ x: a.x, y: u.y }], X = [{ x: u.x, y: a.y }];
    if (f === "x" ? y = s.x === g ? X : q : y = s.y === g ? q : X, t === o) {
      const ce = Math.abs(e[f] - n[f]);
      if (ce <= r) {
        const T = Math.min(r - 1, r - ce);
        s[f] === g ? M[f] = (a[f] > e[f] ? -1 : 1) * T : $[f] = (u[f] > n[f] ? -1 : 1) * T;
      }
    }
    if (t !== o) {
      const ce = f === "x" ? "y" : "x", T = s[f] === l[ce], G = a[ce] > u[ce], A = a[ce] < u[ce];
      (s[f] === 1 && (!T && G || T && A) || s[f] !== 1 && (!T && A || T && G)) && (y = f === "x" ? q : X);
    }
    const oe = { x: a.x + M.x, y: a.y + M.y }, J = { x: u.x + $.x, y: u.y + $.y }, W = Math.max(Math.abs(oe.x - y[0].x), Math.abs(J.x - y[0].x)), P = Math.max(Math.abs(oe.y - y[0].y), Math.abs(J.y - y[0].y));
    W >= P ? (k = (oe.x + J.x) / 2, E = y[0].y) : (k = y[0].x, E = (oe.y + J.y) / 2);
  }
  return [[
    e,
    { x: a.x + M.x, y: a.y + M.y },
    ...y,
    { x: u.x + $.x, y: u.y + $.y },
    n
  ], k, E, N, Y];
}
function Uy(e, t, n, o) {
  const i = Math.min(ya(e, t) / 2, ya(t, n) / 2, o), { x: r, y: s } = t;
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
    sourcePosition: o = fe.Bottom,
    targetX: i,
    targetY: r,
    targetPosition: s = fe.Top,
    borderRadius: l = 5,
    centerX: a,
    centerY: u,
    offset: c = 20
  } = e, [f, g, y, k, E] = Fy({
    source: { x: t, y: n },
    sourcePosition: o,
    target: { x: i, y: r },
    targetPosition: s,
    center: { x: a, y: u },
    offset: c
  });
  return [f.reduce(($, V, S) => {
    let N;
    return S > 0 && S < f.length - 1 ? N = Uy(f[S - 1], V, f[S + 1], l) : N = `${S === 0 ? "M" : "L"}${V.x} ${V.y}`, $ += N, $;
  }, ""), g, y, k, E];
}
function Gy(e) {
  const { sourceX: t, sourceY: n, targetX: o, targetY: i } = e, [r, s, l, a] = zc({
    sourceX: t,
    sourceY: n,
    targetX: o,
    targetY: i
  });
  return [`M ${t},${n}L ${o},${i}`, r, s, l, a];
}
const Yy = /* @__PURE__ */ Le({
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
      const [n, o, i] = Gy(e);
      return Oe(jo, {
        path: n,
        labelX: o,
        labelY: i,
        ...t,
        ...e
      });
    };
  }
}), Wy = Yy, Xy = /* @__PURE__ */ Le({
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
        sourcePosition: e.sourcePosition ?? fe.Bottom,
        targetPosition: e.targetPosition ?? fe.Top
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
}), Fc = Xy, Ky = /* @__PURE__ */ Le({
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
    return () => Oe(Fc, { ...e, ...t, borderRadius: 0 });
  }
}), jy = Ky, Zy = /* @__PURE__ */ Le({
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
        sourcePosition: e.sourcePosition ?? fe.Bottom,
        targetPosition: e.targetPosition ?? fe.Top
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
}), qy = Zy, Jy = /* @__PURE__ */ Le({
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
      const [n, o, i] = Lc({
        ...e,
        sourcePosition: e.sourcePosition ?? fe.Bottom,
        targetPosition: e.targetPosition ?? fe.Top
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
}), Qy = Jy, e0 = {
  input: Py,
  default: Iy,
  output: $y
}, t0 = {
  default: qy,
  straight: Wy,
  step: jy,
  smoothstep: Fc,
  simplebezier: Qy
};
function n0(e, t, n) {
  const o = ve(() => (E) => t.value.get(E)), i = ve(() => (E) => n.value.get(E)), r = ve(() => {
    const E = {
      ...t0,
      ...e.edgeTypes
    }, M = Object.keys(E);
    for (const $ of e.edges)
      $.type && !M.includes($.type) && (E[$.type] = $.type);
    return E;
  }), s = ve(() => {
    const E = {
      ...e0,
      ...e.nodeTypes
    }, M = Object.keys(E);
    for (const $ of e.nodes)
      $.type && !M.includes($.type) && (E[$.type] = $.type);
    return E;
  }), l = ve(() => e.onlyRenderVisibleElements ? Ec(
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
      const E = [];
      for (const M of e.edges) {
        const $ = t.value.get(M.source), V = t.value.get(M.target);
        Jm({
          sourcePos: $.computedPosition || { x: 0, y: 0 },
          targetPos: V.computedPosition || { x: 0, y: 0 },
          sourceWidth: $.dimensions.width,
          sourceHeight: $.dimensions.height,
          targetWidth: V.dimensions.width,
          targetHeight: V.dimensions.height,
          width: e.dimensions.width,
          height: e.dimensions.height,
          viewport: e.viewport
        }) && E.push(M);
      }
      return E;
    }
    return e.edges;
  }), u = ve(() => [...l.value, ...a.value]), c = ve(() => {
    const E = [];
    for (const M of e.nodes)
      M.selected && E.push(M);
    return E;
  }), f = ve(() => {
    const E = [];
    for (const M of e.edges)
      M.selected && E.push(M);
    return E;
  }), g = ve(() => [
    ...c.value,
    ...f.value
  ]), y = ve(() => {
    const E = [];
    for (const M of e.nodes)
      M.dimensions.width && M.dimensions.height && M.handleBounds !== void 0 && E.push(M);
    return E;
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
    getSelectedElements: g,
    getSelectedNodes: c,
    getSelectedEdges: f,
    getNodesInitialized: y,
    areNodesInitialized: k
  };
}
class Cn {
  constructor() {
    this.currentId = 0, this.flows = /* @__PURE__ */ new Map();
  }
  static getInstance() {
    var t;
    const n = (t = vn()) == null ? void 0 : t.appContext.app, o = n?.config.globalProperties.$vueFlowStorage ?? Cn.instance;
    return Cn.instance = o ?? new Cn(), n && (n.config.globalProperties.$vueFlowStorage = Cn.instance), Cn.instance;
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
    const o = Bc(), i = Zi(o), r = {};
    for (const [g, y] of Object.entries(i.hooks)) {
      const k = `on${g.charAt(0).toUpperCase() + g.slice(1)}`;
      r[k] = y.on;
    }
    const s = {};
    for (const [g, y] of Object.entries(i.hooks))
      s[g] = y.trigger;
    const l = ve(() => {
      const g = /* @__PURE__ */ new Map();
      for (const y of i.nodes)
        g.set(y.id, y);
      return g;
    }), a = ve(() => {
      const g = /* @__PURE__ */ new Map();
      for (const y of i.edges)
        g.set(y.id, y);
      return g;
    }), u = n0(i, l, a), c = ky(i, l, a);
    c.setState({ ...i, ...n });
    const f = {
      ...r,
      ...u,
      ...c,
      ...Xh(i),
      nodeLookup: l,
      edgeLookup: a,
      emits: s,
      id: t,
      vueFlowVersion: "1.48.2",
      $destroy: () => {
        this.remove(t);
      }
    };
    return this.set(t, f), f;
  }
  getId() {
    return `vue-flow-${this.currentId++}`;
  }
}
function Fe(e) {
  const t = Cn.getInstance(), n = ds(), o = typeof e == "object", i = o ? e : { id: e }, r = i.id, s = r ?? n?.vueFlowId;
  let l;
  if (n) {
    const a = Vt(pa, null);
    typeof a < "u" && a !== null && (!s || a.id === s) && (l = a);
  }
  if (l || s && (l = t.get(s)), !l || s && l.id !== s) {
    const a = r ?? t.getId(), u = t.create(a, i);
    l = u, (n ?? Aa(!0)).run(() => {
      Te(
        u.applyDefault,
        (f, g, y) => {
          const k = (M) => {
            u.applyNodeChanges(M);
          }, E = (M) => {
            u.applyEdgeChanges(M);
          };
          f ? (u.onNodesChange(k), u.onEdgesChange(E)) : (u.hooks.value.nodesChange.off(k), u.hooks.value.edgesChange.off(E)), y(() => {
            u.hooks.value.nodesChange.off(k), u.hooks.value.edgesChange.off(E);
          });
        },
        { immediate: !0 }
      ), Ao(() => {
        if (l) {
          const f = t.get(l.id);
          f ? f.$destroy() : Ko(`No store instance found for id ${l.id} in storage.`);
        }
      });
    });
  } else
    o && l.setState(i);
  if (n && (In(pa, l), n.vueFlowId = l.id), o) {
    const a = vn();
    a?.type.name !== "VueFlow" && l.emits.error(new et(je.USEVUEFLOW_OPTIONS));
  }
  return l;
}
function o0(e) {
  const { emits: t, dimensions: n } = Fe();
  let o;
  Ht(() => {
    const i = () => {
      var r, s;
      if (!e.value || !(((s = (r = e.value).checkVisibility) == null ? void 0 : s.call(r)) ?? !0))
        return;
      const l = lr(e.value);
      (l.width === 0 || l.height === 0) && t.error(new et(je.MISSING_VIEWPORT_DIMENSIONS)), n.value = { width: l.width || 500, height: l.height || 500 };
    };
    i(), window.addEventListener("resize", i), e.value && (o = new ResizeObserver(() => i()), o.observe(e.value)), Qi(() => {
      window.removeEventListener("resize", i), o && e.value && o.unobserve(e.value);
    });
  });
}
const i0 = {
  name: "UserSelection",
  compatConfig: { MODE: 3 }
}, r0 = /* @__PURE__ */ Le({
  ...i0,
  props: {
    userSelectionRect: {}
  },
  setup(e) {
    return (t, n) => (D(), z("div", {
      class: "vue-flow__selection vue-flow__container",
      style: it({
        width: `${t.userSelectionRect.width}px`,
        height: `${t.userSelectionRect.height}px`,
        transform: `translate(${t.userSelectionRect.x}px, ${t.userSelectionRect.y}px)`
      })
    }, null, 4));
  }
}), s0 = ["tabIndex"], l0 = {
  name: "NodesSelection",
  compatConfig: { MODE: 3 }
}, a0 = /* @__PURE__ */ Le({
  ...l0,
  setup(e) {
    const { emits: t, viewport: n, getSelectedNodes: o, noPanClassName: i, disableKeyboardA11y: r, userSelectionActive: s } = Fe(), l = Vc(), a = ye(null), u = Dc({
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
    Ht(() => {
      var k;
      r.value || (k = a.value) == null || k.focus({ preventScroll: !0 });
    });
    const c = ve(() => Sc(o.value)), f = ve(() => ({
      width: `${c.value.width}px`,
      height: `${c.value.height}px`,
      top: `${c.value.y}px`,
      left: `${c.value.x}px`
    }));
    function g(k) {
      t.selectionContextMenu({ event: k, nodes: o.value });
    }
    function y(k) {
      r.value || jn[k.key] && (k.preventDefault(), l(
        {
          x: jn[k.key].x,
          y: jn[k.key].y
        },
        k.shiftKey
      ));
    }
    return (k, E) => !se(s) && c.value.width && c.value.height ? (D(), z("div", {
      key: 0,
      class: Qe(["vue-flow__nodesselection vue-flow__container", se(i)]),
      style: it({ transform: `translate(${se(n).x}px,${se(n).y}px) scale(${se(n).zoom})` })
    }, [
      C("div", {
        ref_key: "el",
        ref: a,
        class: Qe([{ dragging: se(u) }, "vue-flow__nodesselection-rect"]),
        style: it(f.value),
        tabIndex: se(r) ? void 0 : -1,
        onContextmenu: g,
        onKeydown: y
      }, null, 46, s0)
    ], 6)) : he("", !0);
  }
});
function u0(e, t) {
  return {
    x: e.clientX - t.left,
    y: e.clientY - t.top
  };
}
const c0 = {
  name: "Pane",
  compatConfig: { MODE: 3 }
}, d0 = /* @__PURE__ */ Le({
  ...c0,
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
      getSelectedNodes: f,
      removeNodes: g,
      removeEdges: y,
      selectionMode: k,
      deleteKeyCode: E,
      multiSelectionKeyCode: M,
      multiSelectionActive: $,
      edgeLookup: V,
      nodeLookup: S,
      connectionLookup: N,
      defaultEdgeOptions: Y,
      connectionStartHandle: Z,
      panOnDrag: q
    } = Fe(), X = fn(null), oe = fn(/* @__PURE__ */ new Set()), J = fn(/* @__PURE__ */ new Set()), W = fn(null), P = Ve(() => a.value && (e.isSelecting || r.value)), ce = Ve(() => Z.value !== null);
    let T = !1, G = !1;
    const A = No(E, { actInsideInputWithModifier: !1 }), L = No(M);
    Te(A, (ae) => {
      ae && (g(f.value), y(c.value), u.value = !1);
    }), Te(L, (ae) => {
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
      var re, de, Ne;
      if (W.value = ((re = t.value) == null ? void 0 : re.getBoundingClientRect()) ?? null, !a.value || !e.isSelecting || ae.button !== 0 || ae.target !== X.value || !W.value)
        return;
      (Ne = (de = ae.target) == null ? void 0 : de.setPointerCapture) == null || Ne.call(de, ae.pointerId);
      const { x: Ie, y: me } = u0(ae, W.value);
      G = !0, T = !1, s(), l.value = {
        width: 0,
        height: 0,
        startX: Ie,
        startY: me,
        x: Ie,
        y: me
      }, i.selectionStart(ae);
    }
    function we(ae) {
      var re;
      if (!W.value || !l.value)
        return;
      T = !0;
      const { x: de, y: Ne } = Ot(ae, W.value), { startX: Ie = 0, startY: me = 0 } = l.value, ge = {
        startX: Ie,
        startY: me,
        x: de < Ie ? de : Ie,
        y: Ne < me ? Ne : me,
        width: Math.abs(de - Ie),
        height: Math.abs(Ne - me)
      }, p = oe.value, x = J.value;
      oe.value = new Set(
        Ec(n.value, ge, o.value, k.value === As.Partial, !0).map(
          (d) => d.id
        )
      ), J.value = /* @__PURE__ */ new Set();
      const h = ((re = Y.value) == null ? void 0 : re.selectable) ?? !0;
      for (const d of oe.value) {
        const m = N.value.get(d);
        if (m)
          for (const { edgeId: _ } of m.values()) {
            const b = V.value.get(_);
            b && (b.selectable ?? h) && J.value.add(_);
          }
      }
      if (!ha(p, oe.value)) {
        const d = cn(S.value, oe.value, !0);
        i.nodesChange(d);
      }
      if (!ha(x, J.value)) {
        const d = cn(V.value, J.value);
        i.edgesChange(d);
      }
      l.value = ge, r.value = !0, u.value = !1;
    }
    function Se(ae) {
      var re;
      ae.button !== 0 || !G || ((re = ae.target) == null || re.releasePointerCapture(ae.pointerId), !r.value && l.value && ae.target === X.value && Q(ae), r.value = !1, l.value = null, u.value = oe.value.size > 0, i.selectionEnd(ae), e.selectionKeyPressed && (T = !1), G = !1);
    }
    return (ae, re) => (D(), z("div", {
      ref_key: "container",
      ref: X,
      class: Qe(["vue-flow__pane vue-flow__container", { selection: ae.isSelecting }]),
      onClick: re[0] || (re[0] = (de) => P.value ? void 0 : F(Q, X.value)(de)),
      onContextmenu: re[1] || (re[1] = (de) => F(ee, X.value)(de)),
      onWheelPassive: re[2] || (re[2] = (de) => F(ie, X.value)(de)),
      onPointerenter: re[3] || (re[3] = (de) => P.value ? void 0 : se(i).paneMouseEnter(de)),
      onPointerdown: re[4] || (re[4] = (de) => P.value ? le(de) : se(i).paneMouseMove(de)),
      onPointermove: re[5] || (re[5] = (de) => P.value ? we(de) : se(i).paneMouseMove(de)),
      onPointerup: re[6] || (re[6] = (de) => P.value ? Se(de) : void 0),
      onPointerleave: re[7] || (re[7] = (de) => se(i).paneMouseLeave(de))
    }, [
      Ge(ae.$slots, "default"),
      se(r) && se(l) ? (D(), We(r0, {
        key: 0,
        "user-selection-rect": se(l)
      }, null, 8, ["user-selection-rect"])) : he("", !0),
      se(u) && se(f).length ? (D(), We(a0, { key: 1 })) : he("", !0)
    ], 34));
  }
}), f0 = {
  name: "Transform",
  compatConfig: { MODE: 3 }
}, h0 = /* @__PURE__ */ Le({
  ...f0,
  setup(e) {
    const { viewport: t, fitViewOnInit: n, fitViewOnInitDone: o } = Fe(), i = ve(() => n.value ? !o.value : !1), r = ve(() => `translate(${t.value.x}px,${t.value.y}px) scale(${t.value.zoom})`);
    return (s, l) => (D(), z("div", {
      class: "vue-flow__transformationpane vue-flow__container",
      style: it({ transform: r.value, opacity: i.value ? 0 : void 0 })
    }, [
      Ge(s.$slots, "default")
    ], 4));
  }
}), p0 = {
  name: "Viewport",
  compatConfig: { MODE: 3 }
}, g0 = /* @__PURE__ */ Le({
  ...p0,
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
      panOnDrag: f,
      zoomOnDoubleClick: g,
      zoomOnPinch: y,
      zoomOnScroll: k,
      preventScrolling: E,
      noWheelClassName: M,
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
    } = Fe();
    o0(J);
    const P = fn(!1), ce = fn(!1);
    let T = null, G = !1, A = 0, L = {
      x: 0,
      y: 0,
      zoom: 0
    };
    const F = No(l), Q = No(s), ee = No(r), ie = Ve(
      () => (!Q.value || Q.value && s.value === !0) && (F.value || f.value)
    ), le = Ve(() => F.value || a.value), we = Ve(() => s.value === !0 && ie.value !== !0), Se = Ve(
      () => Q.value && s.value !== !0 || N.value || we.value
    ), ae = Ve(() => S.value !== null);
    Ht(() => {
      if (!J.value) {
        Ko("Viewport element is missing");
        return;
      }
      const me = J.value, ge = me.getBoundingClientRect(), p = $m().clickDistance(W.value).scaleExtent([t.value, n.value]).translateExtent(i.value), x = St(me).call(p), h = x.on("wheel.zoom"), d = to.translate(o.value.x ?? 0, o.value.y ?? 0).scale(An(o.value.zoom ?? 1, t.value, n.value)), m = [
        [0, 0],
        [ge.width, ge.height]
      ], _ = p.constrain()(d, m, i.value);
      p.transform(x, _), p.wheelDelta(Ql), Z.value = p, q.value = x, X.value = h, oe.value = { x: _.x, y: _.y, zoom: _.k }, p.on("start", (b) => {
        var O;
        if (!b.sourceEvent)
          return null;
        A = b.sourceEvent.button, P.value = !0;
        const B = Ne(b.transform);
        ((O = b.sourceEvent) == null ? void 0 : O.type) === "mousedown" && (Y.value = !0), L = B, V.viewportChangeStart(B), V.moveStart({ event: b, flowTransform: B });
      }), p.on("end", (b) => {
        if (!b.sourceEvent)
          return null;
        if (P.value = !1, Y.value = !1, re(ie.value, A ?? 0) && !G && V.paneContextMenu(b.sourceEvent), G = !1, de(L, b.transform)) {
          const O = Ne(b.transform);
          L = O, V.viewportChangeEnd(O), V.moveEnd({ event: b, flowTransform: O });
        }
      }), p.filter((b) => {
        var O;
        const B = ee.value || k.value, R = y.value && b.ctrlKey, U = b.button, H = b.type === "wheel";
        if (U === 1 && b.type === "mousedown" && (Ie(b, "vue-flow__node") || Ie(b, "vue-flow__edge")))
          return !0;
        if (!ie.value && !B && !le.value && !g.value && !y.value || N.value || ae.value && !H || !g.value && b.type === "dblclick" || Ie(b, M.value) && H || Ie(b, $.value) && (!H || le.value && H && !ee.value) || !y.value && b.ctrlKey && H || !B && !le.value && !R && H)
          return !1;
        if (!y && b.type === "touchstart" && ((O = b.touches) == null ? void 0 : O.length) > 1)
          return b.preventDefault(), !1;
        if (!ie.value && (b.type === "mousedown" || b.type === "touchstart") || we.value && Array.isArray(f.value) && f.value.includes(0) && U === 0 || Array.isArray(f.value) && !f.value.includes(U) && (b.type === "mousedown" || b.type === "touchstart"))
          return !1;
        const j = Array.isArray(f.value) && f.value.includes(U) || s.value === !0 && Array.isArray(f.value) && !f.value.includes(0) || !U || U <= 1;
        return (!b.ctrlKey || F.value || H) && j;
      }), Te(
        [N, ie],
        () => {
          N.value && !P.value ? p.on("zoom", null) : N.value || p.on("zoom", (b) => {
            oe.value = { x: b.transform.x, y: b.transform.y, zoom: b.transform.k };
            const O = Ne(b.transform);
            G = re(ie.value, A ?? 0), V.viewportChange(O), V.move({ event: b, flowTransform: O });
          });
        },
        { immediate: !0 }
      ), Te(
        [N, le, u, ee, y, E, M],
        () => {
          le.value && !ee.value && !N.value ? x.on(
            "wheel.zoom",
            (b) => {
              if (Ie(b, M.value))
                return !1;
              const O = ee.value || k.value, B = y.value && b.ctrlKey;
              if (!(!E.value || le.value || O || B))
                return !1;
              b.preventDefault(), b.stopImmediatePropagation();
              const U = x.property("__zoom").k || 1, H = Fi();
              if (!F.value && b.ctrlKey && y.value && H) {
                const $e = Pt(b), Ze = Ql(b), qe = U * 2 ** Ze;
                p.scaleTo(x, qe, $e, b);
                return;
              }
              const j = b.deltaMode === 1 ? 20 : 1;
              let te = u.value === Co.Vertical ? 0 : b.deltaX * j, xe = u.value === Co.Horizontal ? 0 : b.deltaY * j;
              !H && b.shiftKey && u.value !== Co.Vertical && !te && xe && (te = xe, xe = 0), p.translateBy(
                x,
                -(te / U) * c.value,
                -(xe / U) * c.value
              );
              const be = Ne(x.property("__zoom"));
              T && clearTimeout(T), ce.value ? (V.move({ event: b, flowTransform: be }), V.viewportChange(be), T = setTimeout(() => {
                V.moveEnd({ event: b, flowTransform: be }), V.viewportChangeEnd(be), ce.value = !1;
              }, 150)) : (ce.value = !0, V.moveStart({ event: b, flowTransform: be }), V.viewportChangeStart(be));
            },
            { passive: !1 }
          ) : typeof h < "u" && x.on(
            "wheel.zoom",
            function(b, O) {
              const B = !E.value && b.type === "wheel" && !b.ctrlKey, R = ee.value || k.value, U = y.value && b.ctrlKey;
              if (!R && !a.value && !U && b.type === "wheel" || B || Ie(b, M.value))
                return null;
              b.preventDefault(), h.call(this, b, O);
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
    function Ne(me) {
      return {
        x: me.x,
        y: me.y,
        zoom: me.k
      };
    }
    function Ie(me, ge) {
      return me.target.closest(`.${ge}`);
    }
    return (me, ge) => (D(), z("div", {
      ref_key: "viewportRef",
      ref: J,
      class: "vue-flow__viewport vue-flow__container"
    }, [
      Me(d0, {
        "is-selecting": Se.value,
        "selection-key-pressed": se(Q),
        class: Qe({
          connecting: ae.value,
          dragging: se(Y),
          draggable: se(f) === !0 || Array.isArray(se(f)) && se(f).includes(0)
        })
      }, {
        default: yt(() => [
          Me(h0, null, {
            default: yt(() => [
              Ge(me.$slots, "default")
            ]),
            _: 3
          })
        ]),
        _: 3
      }, 8, ["is-selecting", "selection-key-pressed", "class"])
    ], 512));
  }
}), v0 = ["id"], m0 = ["id"], y0 = ["id"], _0 = {
  name: "A11yDescriptions",
  compatConfig: { MODE: 3 }
}, w0 = /* @__PURE__ */ Le({
  ..._0,
  setup(e) {
    const { id: t, disableKeyboardA11y: n, ariaLiveMessage: o } = Fe();
    return (i, r) => (D(), z(pe, null, [
      C("div", {
        id: `${se(gc)}-${se(t)}`,
        style: { display: "none" }
      }, " Press enter or space to select a node. " + ne(se(n) ? "" : "You can then use the arrow keys to move the node around.") + " You can then use the arrow keys to move the node around, press delete to remove it and press escape to cancel. ", 9, v0),
      C("div", {
        id: `${se(vc)}-${se(t)}`,
        style: { display: "none" }
      }, " Press enter or space to select an edge. You can then press delete to remove it or press escape to cancel. ", 8, m0),
      se(n) ? he("", !0) : (D(), z("div", {
        key: 0,
        id: `${se(Vm)}-${se(t)}`,
        "aria-live": "assertive",
        "aria-atomic": "true",
        style: { position: "absolute", width: "1px", height: "1px", margin: "-1px", border: "0", padding: "0", overflow: "hidden", clip: "rect(0px, 0px, 0px, 0px)", "clip-path": "inset(100%)" }
      }, ne(se(o)), 9, y0))
    ], 64));
  }
});
function b0() {
  const e = Fe();
  Te(
    () => e.viewportHelper.value.viewportInitialized,
    (t) => {
      t && setTimeout(() => {
        e.emits.init(e), e.emits.paneReady(e);
      }, 1);
    }
  );
}
function x0(e, t, n) {
  return n === fe.Left ? e - t : n === fe.Right ? e + t : e;
}
function S0(e, t, n) {
  return n === fe.Top ? e - t : n === fe.Bottom ? e + t : e;
}
const Vs = function({
  radius: e = 10,
  centerX: t = 0,
  centerY: n = 0,
  position: o = fe.Top,
  type: i
}) {
  return Oe("circle", {
    class: `vue-flow__edgeupdater vue-flow__edgeupdater-${i}`,
    cx: x0(t, e, o),
    cy: S0(n, e, o),
    r: e,
    stroke: "transparent",
    fill: "transparent"
  });
};
Vs.props = ["radius", "centerX", "centerY", "position", "type"];
Vs.compatConfig = { MODE: 3 };
const _a = Vs, E0 = /* @__PURE__ */ Le({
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
      findNode: f,
      isValidConnection: g,
      multiSelectionActive: y,
      disableKeyboardA11y: k,
      elementsSelectable: E,
      edgesUpdatable: M,
      edgesFocusable: $,
      hooks: V
    } = Fe(), S = ve(() => c(e.id)), { emit: N, on: Y } = py(S.value, r), Z = Vt(ur), q = vn(), X = ye(!1), oe = ye(!1), J = ye(""), W = ye(null), P = ye("source"), ce = ye(null), T = Ve(
      () => typeof S.value.selectable > "u" ? E.value : S.value.selectable
    ), G = Ve(() => typeof S.value.updatable > "u" ? M.value : S.value.updatable), A = Ve(() => typeof S.value.focusable > "u" ? $.value : S.value.focusable);
    In(dy, e.id), In(fy, ce);
    const L = ve(() => S.value.class instanceof Function ? S.value.class(S.value) : S.value.class), F = ve(() => S.value.style instanceof Function ? S.value.style(S.value) : S.value.style), Q = ve(() => {
      const d = S.value.type || "default", m = Z?.[`edge-${d}`];
      if (m)
        return m;
      let _ = S.value.template ?? a.value[d];
      if (typeof _ == "string" && q) {
        const b = Object.keys(q.appContext.components);
        b && b.includes(d) && (_ = cu(d, !1));
      }
      return _ && typeof _ != "string" ? _ : (r.error(new et(je.EDGE_TYPE_MISSING, _)), !1);
    }), { handlePointerDown: ee } = Oc({
      nodeId: J,
      handleId: W,
      type: P,
      isValidConnection: g,
      edgeUpdaterType: P,
      onEdgeUpdate: we,
      onEdgeUpdateEnd: Se
    });
    return () => {
      const d = f(S.value.source), m = f(S.value.target), _ = "pathOptions" in S.value ? S.value.pathOptions : {};
      if (!d && !m)
        return r.error(new et(je.EDGE_SOURCE_TARGET_MISSING, S.value.id, S.value.source, S.value.target)), null;
      if (!d)
        return r.error(new et(je.EDGE_SOURCE_MISSING, S.value.id, S.value.source)), null;
      if (!m)
        return r.error(new et(je.EDGE_TARGET_MISSING, S.value.id, S.value.target)), null;
      if (!S.value || S.value.hidden || d.hidden || m.hidden)
        return null;
      let b;
      o.value === pn.Strict ? b = d.handleBounds.source : b = [...d.handleBounds.source || [], ...d.handleBounds.target || []];
      const O = la(b, S.value.sourceHandle);
      let B;
      o.value === pn.Strict ? B = m.handleBounds.target : B = [...m.handleBounds.target || [], ...m.handleBounds.source || []];
      const R = la(B, S.value.targetHandle), U = O?.position || fe.Bottom, H = R?.position || fe.Top, { x: j, y: te } = no(d, O, U), { x: xe, y: be } = no(m, R, H);
      return S.value.sourceX = j, S.value.sourceY = te, S.value.targetX = xe, S.value.targetY = be, Oe(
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
          tabIndex: A.value ? 0 : void 0,
          "aria-label": S.value.ariaLabel === null ? void 0 : S.value.ariaLabel ?? `Edge from ${S.value.source} to ${S.value.target}`,
          "aria-describedby": A.value ? `${vc}-${t}` : void 0,
          "aria-roledescription": "edge",
          role: A.value ? "group" : "img",
          ...S.value.domAttributes,
          onClick: re,
          onContextmenu: de,
          onDblclick: Ne,
          onMouseenter: Ie,
          onMousemove: me,
          onMouseleave: ge,
          onKeyDown: A.value ? h : void 0
        },
        [
          oe.value ? null : Oe(Q.value === !1 ? a.value.default : Q.value, {
            id: e.id,
            sourceNode: d,
            targetNode: m,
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
            sourceY: te,
            targetX: xe,
            targetY: be,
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
                  onMousedown: p,
                  onMouseenter: ie,
                  onMouseout: le
                },
                Oe(_a, {
                  position: U,
                  centerX: j,
                  centerY: te,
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
                Oe(_a, {
                  position: H,
                  centerX: xe,
                  centerY: be,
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
    function we(d, m) {
      N.update({ event: d, edge: S.value, connection: m });
    }
    function Se(d) {
      N.updateEnd({ event: d, edge: S.value }), oe.value = !1;
    }
    function ae(d, m) {
      d.button === 0 && (oe.value = !0, J.value = m ? S.value.target : S.value.source, W.value = (m ? S.value.targetHandle : S.value.sourceHandle) ?? null, P.value = m ? "target" : "source", N.updateStart({ event: d, edge: S.value }), ee(d));
    }
    function re(d) {
      var m;
      const _ = { event: d, edge: S.value };
      T.value && (s.value = !1, S.value.selected && y.value ? (u([S.value]), (m = ce.value) == null || m.blur()) : n([S.value])), N.click(_);
    }
    function de(d) {
      N.contextMenu({ event: d, edge: S.value });
    }
    function Ne(d) {
      N.doubleClick({ event: d, edge: S.value });
    }
    function Ie(d) {
      N.mouseEnter({ event: d, edge: S.value });
    }
    function me(d) {
      N.mouseMove({ event: d, edge: S.value });
    }
    function ge(d) {
      N.mouseLeave({ event: d, edge: S.value });
    }
    function p(d) {
      ae(d, !0);
    }
    function x(d) {
      ae(d, !1);
    }
    function h(d) {
      var m;
      !k.value && mc.includes(d.key) && T.value && (d.key === "Escape" ? ((m = ce.value) == null || m.blur(), u([c(e.id)])) : n([c(e.id)]));
    }
  }
}), C0 = E0, N0 = /* @__PURE__ */ Le({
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
      findNode: f
    } = Fe(), g = (e = Vt(ur)) == null ? void 0 : e["connection-line"], y = ve(() => {
      var V;
      return f((V = o.value) == null ? void 0 : V.nodeId);
    }), k = ve(() => {
      var V;
      return f((V = i.value) == null ? void 0 : V.nodeId) ?? null;
    }), E = ve(() => ({
      x: (r.value.x - c.value.x) / c.value.zoom,
      y: (r.value.y - c.value.y) / c.value.zoom
    })), M = ve(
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
      if (n.value === pn.Loose) {
        const F = q?.[Z === "source" ? "target" : "source"] ?? [];
        X = [...X, ...F];
      }
      if (!X)
        return null;
      const oe = (Y ? X.find((F) => F.id === Y) : X[0]) ?? null, J = oe?.position ?? fe.Top, { x: W, y: P } = no(y.value, oe, J);
      let ce = null;
      k.value && (n.value === pn.Strict ? ce = ((V = k.value.handleBounds[Z === "source" ? "target" : "source"]) == null ? void 0 : V.find(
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
      const G = s.value ?? a.value.type ?? En.Bezier;
      let A = "";
      const L = {
        sourceX: W,
        sourceY: P,
        sourcePosition: J,
        targetX: E.value.x,
        targetY: E.value.y,
        targetPosition: T
      };
      return G === En.Bezier ? [A] = Rs(L) : G === En.Step ? [A] = Lo({
        ...L,
        borderRadius: 0
      }) : G === En.SmoothStep ? [A] = Lo(L) : G === En.SimpleBezier ? [A] = Lc(L) : A = `M${W},${P} ${E.value.x},${E.value.y}`, Oe(
        "svg",
        { class: "vue-flow__edges vue-flow__connectionline vue-flow__container" },
        Oe(
          "g",
          { class: "vue-flow__connection" },
          g ? Oe(g, {
            sourceX: W,
            sourceY: P,
            sourcePosition: J,
            targetX: E.value.x,
            targetY: E.value.y,
            targetPosition: T,
            sourceNode: y.value,
            sourceHandle: oe,
            targetNode: k.value,
            targetHandle: ce,
            markerEnd: $.value,
            markerStart: M.value,
            connectionStatus: u.value
          }) : Oe("path", {
            d: A,
            class: [a.value.class, u.value, "vue-flow__connection-path"],
            style: {
              ...l.value,
              ...a.value.style
            },
            "marker-end": $.value,
            "marker-start": M.value
          })
        )
      );
    };
  }
}), k0 = N0, T0 = ["id", "markerWidth", "markerHeight", "markerUnits", "orient"], M0 = {
  name: "MarkerType",
  compatConfig: { MODE: 3 }
}, I0 = /* @__PURE__ */ Le({
  ...M0,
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
    return (t, n) => (D(), z("marker", {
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
      t.type === se(ns).ArrowClosed ? (D(), z("polyline", {
        key: 0,
        style: it({
          stroke: t.color,
          fill: t.color,
          strokeWidth: t.strokeWidth
        }),
        "stroke-linecap": "round",
        "stroke-linejoin": "round",
        points: "-5,-4 0,0 -5,4 -5,-4"
      }, null, 4)) : he("", !0),
      t.type === se(ns).Arrow ? (D(), z("polyline", {
        key: 1,
        style: it({
          stroke: t.color,
          strokeWidth: t.strokeWidth
        }),
        "stroke-linecap": "round",
        "stroke-linejoin": "round",
        fill: "none",
        points: "-5,-4 0,0 -5,4"
      }, null, 4)) : he("", !0)
    ], 8, T0));
  }
}), $0 = {
  class: "vue-flow__marker vue-flow__container",
  "aria-hidden": "true"
}, P0 = {
  name: "MarkerDefinitions",
  compatConfig: { MODE: 3 }
}, A0 = /* @__PURE__ */ Le({
  ...P0,
  setup(e) {
    const { id: t, edges: n, connectionLineOptions: o, defaultMarkerColor: i } = Fe(), r = ve(() => {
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
    return (s, l) => (D(), z("svg", $0, [
      C("defs", null, [
        (D(!0), z(pe, null, ze(r.value, (a) => (D(), We(I0, {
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
}), D0 = {
  name: "Edges",
  compatConfig: { MODE: 3 }
}, O0 = /* @__PURE__ */ Le({
  ...D0,
  setup(e) {
    const { findNode: t, getEdges: n, elevateEdgesOnSelect: o } = Fe();
    return (i, r) => (D(), z(pe, null, [
      Me(A0),
      (D(!0), z(pe, null, ze(se(n), (s) => (D(), z("svg", {
        key: s.id,
        class: "vue-flow__edges vue-flow__container",
        style: it({ zIndex: se(Qm)(s, se(t), se(o)) })
      }, [
        Me(se(C0), {
          id: s.id
        }, null, 8, ["id"])
      ], 4))), 128)),
      Me(se(k0))
    ], 64));
  }
}), R0 = /* @__PURE__ */ Le({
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
      getNodeTypes: f,
      nodeExtent: g,
      elevateNodesOnSelect: y,
      disableKeyboardA11y: k,
      ariaLiveMessage: E,
      snapToGrid: M,
      snapGrid: $,
      nodeDragThreshold: V,
      nodesDraggable: S,
      elementsSelectable: N,
      nodesConnectable: Y,
      nodesFocusable: Z,
      hooks: q
    } = Fe(), X = ye(null);
    In(Ac, X), In(Pc, e.id);
    const oe = Vt(ur), J = vn(), W = Vc(), { node: P, parentNode: ce } = Rc(e.id), { emit: T, on: G } = yy(P, s), A = Ve(() => typeof P.draggable > "u" ? S.value : P.draggable), L = Ve(() => typeof P.selectable > "u" ? N.value : P.selectable), F = Ve(() => typeof P.connectable > "u" ? Y.value : P.connectable), Q = Ve(() => typeof P.focusable > "u" ? Z.value : P.focusable), ee = ve(
      () => L.value || A.value || q.value.nodeClick.hasListeners() || q.value.nodeDoubleClick.hasListeners() || q.value.nodeMouseEnter.hasListeners() || q.value.nodeMouseMove.hasListeners() || q.value.nodeMouseLeave.hasListeners()
    ), ie = Ve(() => !!P.dimensions.width && !!P.dimensions.height), le = ve(() => {
      const m = P.type || "default", _ = oe?.[`node-${m}`];
      if (_)
        return _;
      let b = P.template || f.value[m];
      if (typeof b == "string" && J) {
        const O = Object.keys(J.appContext.components);
        O && O.includes(m) && (b = cu(m, !1));
      }
      return b && typeof b != "string" ? b : (s.error(new et(je.NODE_TYPE_MISSING, b)), !1);
    }), we = Dc({
      id: e.id,
      el: X,
      disabled: () => !A.value,
      selectable: L,
      dragHandle: () => P.dragHandle,
      onStart(m) {
        T.dragStart(m);
      },
      onDrag(m) {
        T.drag(m);
      },
      onStop(m) {
        T.dragStop(m);
      },
      onClick(m) {
        h(m);
      }
    }), Se = ve(() => P.class instanceof Function ? P.class(P) : P.class), ae = ve(() => {
      const m = (P.style instanceof Function ? P.style(P) : P.style) || {}, _ = P.width instanceof Function ? P.width(P) : P.width, b = P.height instanceof Function ? P.height(P) : P.height;
      return !m.width && _ && (m.width = typeof _ == "string" ? _ : `${_}px`), !m.height && b && (m.height = typeof b == "string" ? b : `${b}px`), m;
    }), re = Ve(() => Number(P.zIndex ?? ae.value.zIndex ?? 0));
    return c((m) => {
      (m.includes(e.id) || !m.length) && Ne();
    }), Ht(() => {
      Te(
        () => P.hidden,
        (m = !1, _, b) => {
          !m && X.value && (e.resizeObserver.observe(X.value), b(() => {
            X.value && e.resizeObserver.unobserve(X.value);
          }));
        },
        { immediate: !0, flush: "post" }
      );
    }), Te([() => P.type, () => P.sourcePosition, () => P.targetPosition], () => {
      bt(() => {
        u([{ id: e.id, nodeElement: X.value, forceUpdate: !0 }]);
      });
    }), Te(
      [
        () => P.position.x,
        () => P.position.y,
        () => {
          var m;
          return (m = ce.value) == null ? void 0 : m.computedPosition.x;
        },
        () => {
          var m;
          return (m = ce.value) == null ? void 0 : m.computedPosition.y;
        },
        () => {
          var m;
          return (m = ce.value) == null ? void 0 : m.computedPosition.z;
        },
        re,
        () => P.selected,
        () => P.dimensions.height,
        () => P.dimensions.width,
        () => {
          var m;
          return (m = ce.value) == null ? void 0 : m.dimensions.height;
        },
        () => {
          var m;
          return (m = ce.value) == null ? void 0 : m.dimensions.width;
        }
      ],
      ([m, _, b, O, B, R]) => {
        const U = {
          x: m,
          y: _,
          z: R + (y.value && P.selected ? 1e3 : 0)
        };
        typeof b < "u" && typeof O < "u" ? P.computedPosition = Xm({ x: b, y: O, z: B }, U) : P.computedPosition = U;
      },
      { flush: "post", immediate: !0 }
    ), Te([() => P.extent, g], ([m, _], [b, O]) => {
      (m !== b || _ !== O) && de();
    }), P.extent === "parent" || typeof P.extent == "object" && "range" in P.extent && P.extent.range === "parent" ? Xr(() => ie).toBe(!0).then(de) : de(), () => P.hidden ? null : Oe(
      "div",
      {
        ref: X,
        "data-id": P.id,
        class: [
          "vue-flow__node",
          `vue-flow__node-${le.value === !1 ? "default" : P.type || "default"}`,
          {
            [n.value]: A.value,
            dragging: we?.value,
            draggable: A.value,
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
        "aria-describedby": k.value ? void 0 : `${gc}-${t}`,
        "aria-label": P.ariaLabel,
        "aria-roledescription": "node",
        ...P.domAttributes,
        onMouseenter: Ie,
        onMousemove: me,
        onMouseleave: ge,
        onContextmenu: p,
        onClick: h,
        onDblclick: x,
        onKeydown: d
      },
      [
        Oe(le.value === !1 ? f.value.default : le.value, {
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
          onUpdateNodeInternals: Ne
        })
      ]
    );
    function de() {
      const m = P.computedPosition, { computedPosition: _, position: b } = Ds(
        P,
        M.value ? ar(m, $.value) : m,
        s.error,
        g.value,
        ce.value
      );
      (P.computedPosition.x !== _.x || P.computedPosition.y !== _.y) && (P.computedPosition = { ...P.computedPosition, ..._ }), (P.position.x !== b.x || P.position.y !== b.y) && (P.position = b);
    }
    function Ne() {
      X.value && u([{ id: e.id, nodeElement: X.value, forceUpdate: !0 }]);
    }
    function Ie(m) {
      we?.value || T.mouseEnter({ event: m, node: P });
    }
    function me(m) {
      we?.value || T.mouseMove({ event: m, node: P });
    }
    function ge(m) {
      we?.value || T.mouseLeave({ event: m, node: P });
    }
    function p(m) {
      return T.contextMenu({ event: m, node: P });
    }
    function x(m) {
      return T.doubleClick({ event: m, node: P });
    }
    function h(m) {
      L.value && (!o.value || !A.value || V.value > 0) && rs(
        P,
        r.value,
        a,
        l,
        i,
        !1,
        X.value
      ), T.click({ event: m, node: P });
    }
    function d(m) {
      if (!(os(m) || k.value))
        if (mc.includes(m.key) && L.value) {
          const _ = m.key === "Escape";
          rs(
            P,
            r.value,
            a,
            l,
            i,
            _,
            X.value
          );
        } else A.value && P.selected && jn[m.key] && (m.preventDefault(), E.value = `Moved selected node ${m.key.replace("Arrow", "").toLowerCase()}. New position, x: ${~~P.position.x}, y: ${~~P.position.y}`, W(
          {
            x: jn[m.key].x,
            y: jn[m.key].y
          },
          m.shiftKey
        ));
    }
  }
}), V0 = R0, B0 = {
  height: "0",
  width: "0"
}, z0 = {
  name: "EdgeLabelRenderer",
  compatConfig: { MODE: 3 }
}, H0 = /* @__PURE__ */ Le({
  ...z0,
  setup(e) {
    const { viewportRef: t } = Fe(), n = Ve(() => {
      var o;
      return (o = t.value) == null ? void 0 : o.getElementsByClassName("vue-flow__edge-labels")[0];
    });
    return (o, i) => (D(), z("svg", null, [
      (D(), z("foreignObject", B0, [
        (D(), We(cf, {
          to: n.value,
          disabled: !n.value
        }, [
          Ge(o.$slots, "default")
        ], 8, ["to", "disabled"]))
      ]))
    ]));
  }
});
function L0(e = { includeHiddenNodes: !1 }) {
  const { nodes: t } = Fe();
  return ve(() => {
    if (t.value.length === 0)
      return !1;
    for (const n of t.value)
      if ((e.includeHiddenNodes || !n.hidden) && (n?.handleBounds === void 0 || n.dimensions.width === 0 || n.dimensions.height === 0))
        return !1;
    return !0;
  });
}
const F0 = { class: "vue-flow__nodes vue-flow__container" }, U0 = {
  name: "Nodes",
  compatConfig: { MODE: 3 }
}, G0 = /* @__PURE__ */ Le({
  ...U0,
  setup(e) {
    const { getNodes: t, updateNodeDimensions: n, emits: o } = Fe(), i = L0(), r = ye();
    return Te(
      i,
      (s) => {
        s && bt(() => {
          o.nodesInitialized(t.value);
        });
      },
      { immediate: !0 }
    ), Ht(() => {
      r.value = new ResizeObserver((s) => {
        const l = s.map((a) => ({
          id: a.target.getAttribute("data-id"),
          nodeElement: a.target,
          forceUpdate: !0
        }));
        bt(() => n(l));
      });
    }), Qi(() => {
      var s;
      return (s = r.value) == null ? void 0 : s.disconnect();
    }), (s, l) => (D(), z("div", F0, [
      r.value ? (D(!0), z(pe, { key: 0 }, ze(se(t), (a, u, c, f) => {
        const g = [a.id];
        if (f && f.key === a.id && uh(f, g))
          return f;
        const y = (D(), We(se(V0), {
          id: a.id,
          key: a.id,
          "resize-observer": r.value
        }, null, 8, ["id", "resize-observer"]));
        return y.memo = g, y;
      }, l, 0), 128)) : he("", !0)
    ]));
  }
});
function Y0() {
  const { emits: e } = Fe();
  Ht(() => {
    if ($c()) {
      const t = document.querySelector(".vue-flow__pane");
      t && window.getComputedStyle(t).zIndex !== "1" && e.error(new et(je.MISSING_STYLES));
    }
  });
}
const W0 = /* @__PURE__ */ C("div", { class: "vue-flow__edge-labels" }, null, -1), X0 = {
  name: "VueFlow",
  compatConfig: { MODE: 3 }
}, K0 = /* @__PURE__ */ Le({
  ...X0,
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
    const o = e, i = xf(), r = Er(o, "modelValue", n), s = Er(o, "nodes", n), l = Er(o, "edges", n), a = Fe(o), u = xy({ modelValue: r, nodes: s, edges: l }, o, a);
    return Ey(n, a.hooks), b0(), Y0(), In(ur, i), ws(u), t(a), (c, f) => (D(), z("div", {
      ref: se(a).vueFlowRef,
      class: "vue-flow"
    }, [
      Me(g0, null, {
        default: yt(() => [
          Me(O0),
          W0,
          Me(G0),
          Ge(c.$slots, "zoom-pane")
        ]),
        _: 3
      }),
      Ge(c.$slots, "default"),
      Me(w0)
    ], 512));
  }
}), j0 = {
  name: "Panel",
  compatConfig: { MODE: 3 }
}, Z0 = /* @__PURE__ */ Le({
  ...j0,
  props: {
    position: {}
  },
  setup(e) {
    const t = e, { userSelectionActive: n } = Fe(), o = ve(() => `${t.position}`.split("-"));
    return (i, r) => (D(), z("div", {
      class: Qe(["vue-flow__panel", o.value]),
      style: it({ pointerEvents: se(n) ? "none" : "all" })
    }, [
      Ge(i.$slots, "default")
    ], 6));
  }
});
var qt = /* @__PURE__ */ ((e) => (e.Lines = "lines", e.Dots = "dots", e))(qt || {});
const Uc = function({ dimensions: e, size: t, color: n }) {
  return Oe("path", {
    stroke: n,
    "stroke-width": t,
    d: `M${e[0] / 2} 0 V${e[1]} M0 ${e[1] / 2} H${e[0]}`
  });
}, Gc = function({ radius: e, color: t }) {
  return Oe("circle", { cx: e, cy: e, r: e, fill: t });
};
qt.Lines + "", qt.Dots + "";
const q0 = {
  [qt.Dots]: "#81818a",
  [qt.Lines]: "#eee"
}, J0 = ["id", "x", "y", "width", "height", "patternTransform"], Q0 = {
  key: 2,
  height: "100",
  width: "100"
}, e_ = ["fill"], t_ = ["x", "y", "fill"], n_ = {
  name: "Background",
  compatConfig: { MODE: 3 }
}, o_ = /* @__PURE__ */ Le({
  ...n_,
  props: {
    id: {},
    variant: { default: () => qt.Dots },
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
    const { id: t, viewport: n } = Fe(), o = ve(() => {
      const s = n.value.zoom, [l, a] = Array.isArray(e.gap) ? e.gap : [e.gap, e.gap], u = [l * s || 1, a * s || 1], c = e.size * s, [f, g] = Array.isArray(e.offset) ? e.offset : [e.offset, e.offset], y = [f * s || 1 + u[0] / 2, g * s || 1 + u[1] / 2];
      return {
        scaledGap: u,
        offset: y,
        size: c
      };
    }), i = Ve(() => `pattern-${t}${e.id ? `-${e.id}` : ""}`), r = Ve(() => e.color || e.patternColor || q0[e.variant || qt.Dots]);
    return (s, l) => (D(), z("svg", {
      class: "vue-flow__background vue-flow__container",
      style: it({
        height: `${s.height > 100 ? 100 : s.height}%`,
        width: `${s.width > 100 ? 100 : s.width}%`
      })
    }, [
      Ge(s.$slots, "pattern-container", { id: i.value }, () => [
        C("pattern", {
          id: i.value,
          x: se(n).x % o.value.scaledGap[0],
          y: se(n).y % o.value.scaledGap[1],
          width: o.value.scaledGap[0],
          height: o.value.scaledGap[1],
          patternTransform: `translate(-${o.value.offset[0]},-${o.value.offset[1]})`,
          patternUnits: "userSpaceOnUse"
        }, [
          Ge(s.$slots, "pattern", {}, () => [
            s.variant === se(qt).Lines ? (D(), We(se(Uc), {
              key: 0,
              size: s.lineWidth,
              color: r.value,
              dimensions: o.value.scaledGap
            }, null, 8, ["size", "color", "dimensions"])) : s.variant === se(qt).Dots ? (D(), We(se(Gc), {
              key: 1,
              color: r.value,
              radius: o.value.size / 2
            }, null, 8, ["color", "radius"])) : he("", !0),
            s.bgColor ? (D(), z("svg", Q0, [
              C("rect", {
                width: "100%",
                height: "100%",
                fill: s.bgColor
              }, null, 8, e_)
            ])) : he("", !0)
          ])
        ], 8, J0)
      ]),
      C("rect", {
        x: s.x,
        y: s.y,
        width: "100%",
        height: "100%",
        fill: `url(#${i.value})`
      }, null, 8, t_),
      Ge(s.$slots, "default", { id: i.value })
    ], 4));
  }
}), i_ = {
  name: "ControlButton",
  compatConfig: { MODE: 3 }
}, r_ = (e, t) => {
  const n = e.__vccOpts || e;
  for (const [o, i] of t)
    n[o] = i;
  return n;
}, s_ = {
  type: "button",
  class: "vue-flow__controls-button"
};
function l_(e, t, n, o, i, r) {
  return D(), z("button", s_, [
    Ge(e.$slots, "default")
  ]);
}
const di = /* @__PURE__ */ r_(i_, [["render", l_]]), a_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 32 32"
}, u_ = /* @__PURE__ */ C("path", { d: "M32 18.133H18.133V32h-4.266V18.133H0v-4.266h13.867V0h4.266v13.867H32z" }, null, -1), c_ = [
  u_
];
function d_(e, t) {
  return D(), z("svg", a_, c_);
}
const f_ = { render: d_ }, h_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 32 5"
}, p_ = /* @__PURE__ */ C("path", { d: "M0 0h32v4.2H0z" }, null, -1), g_ = [
  p_
];
function v_(e, t) {
  return D(), z("svg", h_, g_);
}
const m_ = { render: v_ }, y_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 32 30"
}, __ = /* @__PURE__ */ C("path", { d: "M3.692 4.63c0-.53.4-.938.939-.938h5.215V0H4.708C2.13 0 0 2.054 0 4.63v5.216h3.692V4.631zM27.354 0h-5.2v3.692h5.17c.53 0 .984.4.984.939v5.215H32V4.631A4.624 4.624 0 0 0 27.354 0zm.954 24.83c0 .532-.4.94-.939.94h-5.215v3.768h5.215c2.577 0 4.631-2.13 4.631-4.707v-5.139h-3.692v5.139zm-23.677.94a.919.919 0 0 1-.939-.94v-5.138H0v5.139c0 2.577 2.13 4.707 4.708 4.707h5.138V25.77H4.631z" }, null, -1), w_ = [
  __
];
function b_(e, t) {
  return D(), z("svg", y_, w_);
}
const x_ = { render: b_ }, S_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 25 32"
}, E_ = /* @__PURE__ */ C("path", { d: "M21.333 10.667H19.81V7.619C19.81 3.429 16.38 0 12.19 0 8 0 4.571 3.429 4.571 7.619v3.048H3.048A3.056 3.056 0 0 0 0 13.714v15.238A3.056 3.056 0 0 0 3.048 32h18.285a3.056 3.056 0 0 0 3.048-3.048V13.714a3.056 3.056 0 0 0-3.048-3.047zM12.19 24.533a3.056 3.056 0 0 1-3.047-3.047 3.056 3.056 0 0 1 3.047-3.048 3.056 3.056 0 0 1 3.048 3.048 3.056 3.056 0 0 1-3.048 3.047zm4.724-13.866H7.467V7.619c0-2.59 2.133-4.724 4.723-4.724 2.591 0 4.724 2.133 4.724 4.724v3.048z" }, null, -1), C_ = [
  E_
];
function N_(e, t) {
  return D(), z("svg", S_, C_);
}
const k_ = { render: N_ }, T_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 25 32"
}, M_ = /* @__PURE__ */ C("path", { d: "M21.333 10.667H19.81V7.619C19.81 3.429 16.38 0 12.19 0c-4.114 1.828-1.37 2.133.305 2.438 1.676.305 4.42 2.59 4.42 5.181v3.048H3.047A3.056 3.056 0 0 0 0 13.714v15.238A3.056 3.056 0 0 0 3.048 32h18.285a3.056 3.056 0 0 0 3.048-3.048V13.714a3.056 3.056 0 0 0-3.048-3.047zM12.19 24.533a3.056 3.056 0 0 1-3.047-3.047 3.056 3.056 0 0 1 3.047-3.048 3.056 3.056 0 0 1 3.048 3.048 3.056 3.056 0 0 1-3.048 3.047z" }, null, -1), I_ = [
  M_
];
function $_(e, t) {
  return D(), z("svg", T_, I_);
}
const P_ = { render: $_ }, A_ = {
  name: "Controls",
  compatConfig: { MODE: 3 }
}, D_ = /* @__PURE__ */ Le({
  ...A_,
  props: {
    showZoom: { type: Boolean, default: !0 },
    showFitView: { type: Boolean, default: !0 },
    showInteractive: { type: Boolean, default: !0 },
    fitViewParams: {},
    position: { default: () => pc.BottomLeft }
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
      maxZoom: f
    } = Fe(), g = Ve(() => n.value || o.value || i.value), y = Ve(() => u.value.zoom <= c.value), k = Ve(() => u.value.zoom >= f.value);
    function E() {
      s(), t("zoomIn");
    }
    function M() {
      l(), t("zoomOut");
    }
    function $() {
      a(e.fitViewParams), t("fitView");
    }
    function V() {
      r(!g.value), t("interactionChange", !g.value);
    }
    return (S, N) => (D(), We(se(Z0), {
      class: "vue-flow__controls",
      position: S.position
    }, {
      default: yt(() => [
        Ge(S.$slots, "top"),
        S.showZoom ? (D(), z(pe, { key: 0 }, [
          Ge(S.$slots, "control-zoom-in", {}, () => [
            Me(di, {
              class: "vue-flow__controls-zoomin",
              disabled: k.value,
              onClick: E
            }, {
              default: yt(() => [
                Ge(S.$slots, "icon-zoom-in", {}, () => [
                  (D(), We(Hn(se(f_))))
                ])
              ]),
              _: 3
            }, 8, ["disabled"])
          ]),
          Ge(S.$slots, "control-zoom-out", {}, () => [
            Me(di, {
              class: "vue-flow__controls-zoomout",
              disabled: y.value,
              onClick: M
            }, {
              default: yt(() => [
                Ge(S.$slots, "icon-zoom-out", {}, () => [
                  (D(), We(Hn(se(m_))))
                ])
              ]),
              _: 3
            }, 8, ["disabled"])
          ])
        ], 64)) : he("", !0),
        S.showFitView ? Ge(S.$slots, "control-fit-view", { key: 1 }, () => [
          Me(di, {
            class: "vue-flow__controls-fitview",
            onClick: $
          }, {
            default: yt(() => [
              Ge(S.$slots, "icon-fit-view", {}, () => [
                (D(), We(Hn(se(x_))))
              ])
            ]),
            _: 3
          })
        ]) : he("", !0),
        S.showInteractive ? Ge(S.$slots, "control-interactive", { key: 2 }, () => [
          S.showInteractive ? (D(), We(di, {
            key: 0,
            class: "vue-flow__controls-interactive",
            onClick: V
          }, {
            default: yt(() => [
              g.value ? Ge(S.$slots, "icon-unlock", { key: 0 }, () => [
                (D(), We(Hn(se(P_))))
              ]) : he("", !0),
              g.value ? he("", !0) : Ge(S.$slots, "icon-lock", { key: 1 }, () => [
                (D(), We(Hn(se(k_))))
              ])
            ]),
            _: 3
          })) : he("", !0)
        ]) : he("", !0),
        Ge(S.$slots, "default")
      ]),
      _: 3
    }, 8, ["position"]));
  }
}), O_ = ["title"], R_ = ["src"], V_ = {
  key: 2,
  class: "wf-fallback-icon"
}, B_ = { class: "node-name" }, z_ = {
  __name: "CanvasNodeDefault",
  props: ["id", "data", "selected"],
  setup(e) {
    const t = e, n = ye(!1), o = ve(() => ({ node: !0, selected: t.selected, success: t.data.state === "COMPLETED", error: t.data.state === "FAILED", running: t.data.state === "RUNNING", waiting: t.data.state?.startsWith("WAITING"), skipped: t.data.state === "SKIPPED", trigger: t.data.component === "core.trigger" }));
    return (i, r) => (D(), z("div", {
      class: Qe(o.value),
      title: e.data.error || e.data.label
    }, [
      e.data.component !== "core.trigger" ? (D(), We(se(oo), {
        key: 0,
        type: "target",
        position: se(fe).Left
      }, null, 8, ["position"])) : he("", !0),
      e.data.icon && !n.value ? (D(), z("img", {
        key: 1,
        src: e.data.icon,
        alt: "",
        onError: r[0] || (r[0] = (s) => n.value = !0)
      }, null, 40, R_)) : (D(), z("span", V_, "◇")),
      C("span", B_, ne(e.data.label), 1),
      C("small", null, ne(e.data.stateLabel || e.data.subtitle), 1),
      (D(!0), z(pe, null, ze(e.data.outputs, (s, l) => (D(), z(pe, { key: l }, [
        Me(se(oo), {
          type: "source",
          id: String(l),
          position: se(fe).Right,
          style: it({ top: `${(l + 1) / (e.data.outputs.length + 1) * 100}%` })
        }, null, 8, ["id", "position", "style"]),
        e.data.outputs.length > 1 ? (D(), z("span", {
          key: 0,
          class: "port-label",
          style: it({ top: `${(l + 1) / (e.data.outputs.length + 1) * 100}%` })
        }, ne(s), 5)) : he("", !0)
      ], 64))), 128))
    ], 10, O_));
  }
}, H_ = ["id"], L_ = /* @__PURE__ */ Le({
  __name: "CanvasArrowHeadMarker",
  props: {
    id: {}
  },
  setup(e) {
    return (t, n) => (D(), z("svg", null, [
      C("defs", null, [
        C("marker", {
          id: e.id,
          viewBox: "-10 -10 20 20",
          refX: "0",
          refY: "0",
          markerWidth: "12.5",
          markerHeight: "12.5",
          markerUnits: "strokeWidth",
          orient: "auto-start-reverse"
        }, [...n[0] || (n[0] = [
          C("polyline", {
            "stroke-linecap": "round",
            "stroke-linejoin": "round",
            points: "-5,-4 0,0 -5,4 -5,-4",
            "stroke-width": "2",
            stroke: "context-stroke",
            fill: "context-stroke"
          }, null, -1)
        ])], 8, H_)
      ])
    ]));
  }
}), wa = { Main: "main" }, F_ = 130, ba = 40, xa = 16, U_ = 20, G_ = (e, t) => e - U_ > t;
function Y_(e, {
  connectionType: t = wa.Main,
  useBezierPath: n = !1
} = {}) {
  const { targetX: o, targetY: i, sourceX: r, sourceY: s, sourcePosition: l, targetPosition: a } = e, u = s === i;
  if (n || !G_(r, o) || t !== wa.Main) {
    const k = Rs(e);
    return {
      segments: [k],
      labelPosition: [k[1], k[2]],
      isConnectorStraight: u
    };
  }
  const c = (r + o) / 2, f = s + F_, g = Lo({
    sourceX: r,
    sourceY: s,
    targetX: c,
    targetY: f,
    sourcePosition: l,
    targetPosition: fe.Right,
    borderRadius: xa,
    offset: ba
  }), y = Lo({
    sourceX: c,
    sourceY: f,
    targetX: o,
    targetY: i,
    sourcePosition: fe.Left,
    targetPosition: a,
    borderRadius: xa,
    offset: ba
  });
  return {
    segments: [g, y],
    labelPosition: [c, f],
    isConnectorStraight: u
  };
}
const W_ = {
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
    const t = e, n = ve(() => Y_(t));
    return (o, i) => (D(), z(pe, null, [
      (D(!0), z(pe, null, ze(n.value.segments, (r, s) => (D(), We(se(jo), {
        key: s,
        id: `${e.id}-${s}`,
        path: r[0],
        "marker-end": s === n.value.segments.length - 1 ? "url(#workflow-arrow)" : void 0,
        class: Qe({ traversed: e.data?.traversed, selected: e.selected })
      }, null, 8, ["id", "path", "marker-end", "class"]))), 128)),
      e.data?.label ? (D(), We(se(H0), { key: 0 }, {
        default: yt(() => [
          C("span", {
            class: "edge-label",
            style: it({
              transform: `translate(-50%,-50%) translate(${n.value.labelPosition[0]}px,${n.value.labelPosition[1]}px)`
            })
          }, ne(e.data.label), 5)
        ]),
        _: 1
      })) : he("", !0)
    ], 64));
  }
}, X_ = {
  key: 0,
  class: "wf-error",
  role: "alert"
}, K_ = { class: "wf-list-heading" }, j_ = { class: "wf-file-actions" }, Z_ = { class: "wf-list" }, q_ = ["onClick"], J_ = { key: 0 }, Q_ = { class: "wf-toolbar" }, ew = ["disabled"], tw = {
  key: 0,
  class: "wf-enabled"
}, nw = ["disabled"], ow = ["value"], iw = ["disabled"], rw = ["disabled"], sw = ["disabled"], lw = ["disabled"], aw = {
  key: 0,
  class: "wf-update-panel",
  role: "alertdialog",
  "aria-label": "Удаление процесса"
}, uw = ["disabled"], cw = ["disabled"], dw = {
  key: 1,
  class: "wf-update-panel",
  open: ""
}, fw = {
  key: 0,
  class: "wf-hint"
}, hw = { class: "wf-merge-values" }, pw = ["onUpdate:modelValue", "disabled", "aria-label"], gw = ["disabled"], vw = {
  key: 0,
  class: "wf-hint"
}, mw = ["disabled"], yw = {
  key: 2,
  class: "wf-debug-banner"
}, _w = { key: 0 }, ww = {
  key: 3,
  class: "wf-simulation-cleanup"
}, bw = { class: "wf-workspace" }, xw = {
  key: 0,
  class: "wf-catalog"
}, Sw = ["onClick"], Ew = ["src"], Cw = { class: "wf-file-actions" }, Nw = { class: "wf-canvas" }, kw = { class: "wf-inspector" }, Tw = ["src"], Mw = { class: "wf-hint" }, Iw = { key: 0 }, $w = { key: 1 }, Pw = { key: 2 }, Aw = { key: 3 }, Dw = ["value"], Ow = ["aria-label", "value", "onChange"], Rw = ["value"], Vw = ["checked", "onChange"], Bw = ["value", "onChange"], zw = ["type", "value", "onChange"], Hw = ["value", "onChange"], Lw = {
  key: 5,
  class: "wf-trigger-action"
}, Fw = ["checked"], Uw = ["onUpdate:modelValue"], Gw = ["onUpdate:modelValue"], Yw = ["value"], Ww = { key: 0 }, Xw = ["value", "onChange"], Kw = { key: 1 }, jw = ["value", "onChange"], Zw = { key: 2 }, qw = ["onUpdate:modelValue"], Jw = ["onClick"], Qw = ["value"], eb = ["value"], tb = ["checked"], nb = ["checked"], ob = { key: 0 }, ib = { open: "" }, rb = { open: "" }, sb = { open: "" }, lb = {
  key: 1,
  class: "wf-empty"
}, ab = ["onClick"], ub = { key: 0 }, cb = { key: 0 }, db = ["onClick"], fb = {
  key: 0,
  class: "wf-context-entry"
}, hb = {
  key: 3,
  class: "wf-modal-backdrop"
}, pb = {
  class: "wf-input-picker",
  role: "dialog",
  "aria-modal": "true",
  "aria-label": "Импорт процесса"
}, gb = ["onUpdate:modelValue"], vb = ["value"], mb = ["onUpdate:modelValue"], yb = ["value"], _b = { key: 0 }, wb = ["disabled"], bb = {
  key: 4,
  class: "wf-modal-backdrop"
}, xb = {
  class: "wf-input-picker",
  role: "dialog",
  "aria-modal": "true",
  "aria-label": "Проверка шага"
}, Sb = {
  class: "wf-input-picker",
  role: "dialog",
  "aria-modal": "true",
  "aria-label": "Вход симуляции"
}, Eb = ["value"], Cb = { class: "wf-input-search" }, Nb = { key: 0 }, kb = { class: "wf-input-results" }, Tb = ["onClick"], Mb = { key: 0 }, Ib = ["disabled"], $b = {
  __name: "Editor",
  setup(e) {
    const t = globalThis.SecretaryI18n?.t || ((I) => I), n = ye([]), o = ye([]), i = ye([]), r = ye(null), s = ye(null), l = ye(null), a = ye(""), u = ye(""), c = ye(!1), f = ye(""), g = ye(""), y = ye(""), k = ye([]), E = ye(!1), M = ye(null), $ = ye(""), V = ye(""), S = ye("parameters"), N = ye("{}"), Y = ye(null), Z = ye(!1), q = ye({}), X = ye(!1), oe = ye(null), J = ye(null), W = ye(null), P = ye({ plugins: {}, bindings: {} }), ce = ye(!1), T = ye("{}"), G = ye(""), A = ye("{}"), { fitView: L, setViewport: F, getViewport: Q } = Fe();
    let ee, ie, le, we, Se = [], ae = [], re = !1, de = Promise.resolve(), Ne = !1;
    const Ie = {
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
    }, me = (I) => t(Ie[I] || I || "");
    async function ge(I, v = {}) {
      const w = await fetch("/api/v1/" + I, {
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        ...v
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
    async function p(I) {
      u.value = "";
      try {
        return await I();
      } catch (v) {
        u.value = v.message;
      }
    }
    const x = ve(
      () => o.value.filter(
        (I) => !V.value || `${I.name} ${I.id}`.toLowerCase().includes(V.value.toLowerCase())
      )
    ), h = ve(
      () => Object.fromEntries(o.value.map((I) => [I.id, I]))
    ), d = ve(
      () => s.value?.nodes.find((I) => I.id === a.value)
    ), m = ve(
      () => Object.entries(
        h.value[d.value?.type]?.parameters_schema?.properties || {}
      ).filter(
        ([I]) => d.value?.type !== "core.trigger" || !["action", "object_types"].includes(I)
      )
    );
    function _(I) {
      const v = i.value[Number(I)];
      if (!v) return;
      ct();
      const { package_id: w, capability_id: K, component_id: Ce, component_version: _n } = v;
      Object.assign(d.value.parameters, {
        package_id: w,
        capability_id: K,
        component_id: Ce,
        component_version: _n
      }), d.value.parameters.config ||= {}, N.value = Pe(d.value.parameters), dt();
    }
    const b = [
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
      N.value = Pe(d.value.parameters), dt();
    }
    function B(I) {
      ct(), I ? d.value.parameters.action = {
        id: "action-" + crypto.randomUUID().slice(0, 8),
        label: d.value.name || "Запустить процесс",
        checks: []
      } : delete d.value.parameters.action, O();
    }
    function R() {
      ct();
      const I = d.value.parameters.action;
      I.checks ||= [], I.checks.push({
        path: "title",
        operator: "contains",
        value: "",
        ignore_case: !0
      }), O();
    }
    function U(I) {
      ct(), d.value.parameters.action.checks.splice(I, 1), O();
    }
    function H(I, v) {
      p(() => {
        if (ct(), ["in", "not_in"].includes(I.operator) || typeof I.value == "object")
          I.value = JSON.parse(v);
        else if (typeof I.value == "number") {
          const w = Number(v);
          if (!v.trim() || !Number.isFinite(w)) throw Error("Укажите число");
          I.value = w;
        } else if (typeof I.value == "boolean") {
          if (!["true", "false"].includes(v))
            throw Error("Укажите true или false");
          I.value = v === "true";
        } else I.value = v;
        O();
      });
    }
    function j(I, v) {
      ct(), I.value = { string: "", number: 0, boolean: !1, object: [] }[v], O();
    }
    function te(I, v) {
      const w = d.value.parameters[I];
      return v.type === "string" ? w || "" : Pe(w);
    }
    function xe(I, v, w) {
      p(() => {
        ct();
        let K = w;
        v.type === "boolean" ? K = w : v.type === "number" || v.type === "integer" ? K = Number(w) : v.type !== "string" && (K = JSON.parse(w)), d.value.parameters[I] = K, I === "object_type" && delete d.value.parameters.object_types, N.value = Pe(d.value.parameters), dt();
      });
    }
    const be = ve(
      () => l.value?.steps.find((I) => I.node_id === a.value)
    ), $e = ve(
      () => Y.value === null ? null : l.value?.history[Y.value]
    ), Ze = ve(
      () => s.value?.nodes.filter((I) => I.type === "core.trigger") || []
    );
    function qe(I) {
      if (!I || I.type === "core.finish") return [];
      const v = [...h.value[I.type]?.outputs || ["Далее"]];
      return (I.settings?.on_error || I.parameters?.on_error) === "branch" && v.push("Ошибка"), v;
    }
    function vt(I) {
      return s.value?.nodes.find((v) => v.id === I)?.name || I;
    }
    function ut(I, v) {
      l.value || (ct(), (d.value.settings ??= {})[I] = v, dt());
    }
    const mn = ve(
      () => s.value?.nodes.map((I) => {
        const v = l.value?.steps.find((K) => K.node_id === I.id), w = h.value[I.type] || I.component_snapshot || {};
        return {
          id: I.id,
          type: "workflow",
          position: { x: I.position[0], y: I.position[1] },
          data: {
            label: I.name,
            component: I.type,
            icon: w.icon,
            outputs: qe(I),
            state: v?.state,
            stateLabel: me(v?.state),
            error: v?.error,
            subtitle: w.name || I.type
          },
          selected: I.id === a.value,
          draggable: !l.value
        };
      }) || []
    ), Zo = ve(() => {
      const I = [];
      for (const [v, w] of Object.entries(s.value?.connections || {}))
        for (const [K, Ce] of (w.main || []).entries())
          for (const _n of Ce) {
            const gd = l.value?.history.some(
              (so) => so.kind === "transition" && so.data.from === v && so.data.to === _n.node
            );
            I.push({
              id: `${v}:${K}:${_n.node}`,
              type: "workflow",
              source: v,
              target: _n.node,
              sourceHandle: String(K),
              data: {
                traversed: gd,
                label: qe(s.value.nodes.find((so) => so.id === v))[K]
              }
            });
          }
      return I;
    }), tt = ve(
      () => $e.value?.data || {
        input: be.value?.input,
        output: be.value?.output,
        changes: l.value?.history.filter((I) => I.step_id === be.value?.id).flatMap((I) => I.data.changes || [])
      }
    ), Pe = (I) => JSON.stringify(I ?? null, null, 2), yn = (I) => JSON.parse(JSON.stringify(I));
    function ro() {
      const I = document.querySelector('[data-panel="workflows"]');
      I && I.click(), document.body.classList.add("workflow-settings");
    }
    function Bs() {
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
    function zs() {
      Ne && fetch("/api/v1/admin/workflow-session", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        credentials: "same-origin",
        body: Bs(),
        keepalive: !0
      }).catch(() => {
      });
    }
    function Ft() {
      Ne && (clearTimeout(we), we = setTimeout(
        () => ge("admin/workflow-session", {
          method: "PUT",
          body: Bs()
        }).catch((I) => u.value = I.message),
        250
      ));
    }
    async function On() {
      const [I, v] = await Promise.all([
        ge("admin/workflows"),
        ge("admin/workflow-components")
      ]);
      n.value = I.items, o.value = v.items, i.value = v.optional_targets || [];
    }
    async function Ut(I, v = null, w = {}) {
      await p(async () => {
        r.value = await ge(`admin/workflows/${encodeURIComponent(I)}`), q.value = {}, X.value = !1, l.value = v ? await ge(`admin/workflow-runs/${v}`) : null, s.value = yn(l.value?.graph || r.value.draft), a.value = w.node || "", S.value = w.inspector || "parameters", Y.value = null, Se = [], ae = [], await bt(), w.viewport ? F(w.viewport) : L({ padding: 0.2 }), Ft();
      });
    }
    function ct() {
      re || l.value || (Se.push(JSON.stringify(s.value)), Se.length > 50 && Se.shift(), ae = []);
    }
    function dt() {
      f.value = "", clearTimeout(le), le = setTimeout(() => Tt(!1), 600);
    }
    async function Tt(I = !0) {
      if (!r.value || l.value) return;
      const v = r.value.id, w = yn(s.value);
      de = de.catch(() => {
      }).then(async () => {
        const K = r.value;
        if (!K || K.id !== v) return;
        const Ce = await ge(`admin/workflows/${encodeURIComponent(v)}`, {
          method: "PUT",
          body: JSON.stringify({
            name: K.name,
            description: K.description,
            enabled: K.enabled,
            revision: K.draft_revision,
            graph: w
          })
        });
        r.value?.id === v && (r.value.draft_revision = Ce.draft_revision, r.value.pending_update = Ce.pending_update, f.value = t("Сохранено"));
      });
      try {
        await de;
      } catch (K) {
        if (u.value = K.message, I) throw K;
      }
    }
    async function Yc() {
      await p(async () => {
        clearTimeout(le), await Tt(), q.value = {};
      });
    }
    function Wc(I) {
      return {
        "/draft/graph": "Граф черновика целиком",
        "/published/graph": "Опубликованный граф целиком"
      }[I.path] || I.path;
    }
    async function Hs() {
      const I = r.value, v = await ge(
        `admin/workflows/${encodeURIComponent(I.id)}/preview-update`,
        {
          method: "POST",
          body: JSON.stringify({
            revision: I.draft_revision,
            update_id: I.pending_update.id,
            resolutions: q.value
          })
        }
      );
      return r.value.pending_update = v, v;
    }
    async function Xc() {
      await p(async () => {
        c.value = !0, clearTimeout(le), await Tt(), await Hs();
      }), c.value = !1;
    }
    async function Kc() {
      await p(async () => {
        if (c.value = !0, clearTimeout(le), await Tt(), (await Hs()).unresolved > 0) {
          u.value = "Выберите версии для всех конфликтов. Если изменились связи между шагами, выберите граф целиком.";
          return;
        }
        const v = r.value;
        await ge(`admin/workflows/${encodeURIComponent(v.id)}/resolve-update`, {
          method: "POST",
          body: JSON.stringify({
            revision: v.draft_revision,
            update_id: v.pending_update.id,
            resolutions: q.value
          })
        }), await Ut(v.id);
      }), c.value = !1;
    }
    async function jc() {
      await p(async () => {
        c.value = !0, clearTimeout(le), await de.catch(() => {
        }), await ge(`admin/workflows/${encodeURIComponent(r.value.id)}`, {
          method: "DELETE"
        }), r.value = null, s.value = null, l.value = null, X.value = !1, Ft(), await On();
      }), c.value = !1;
    }
    async function Zc() {
      await p(async () => {
        c.value = !0, await Tt();
        const I = await ge(`admin/workflows/${r.value.id}/publish`, {
          method: "POST",
          body: JSON.stringify({ revision: r.value.draft_revision })
        });
        r.value.published_version = I.version, f.value = `${t("Опубликована версия")} ${I.version}`;
      }), c.value = !1;
    }
    async function qc() {
      await p(async () => {
        const I = await ge("admin/workflows", {
          method: "POST",
          body: JSON.stringify({ name: t("Новый процесс") })
        });
        await On(), await Ut(I.id);
      });
    }
    async function Jc() {
      await p(async () => {
        l.value || await Tt(), r.value = null, s.value = null, l.value = null, Ft(), await On();
      });
    }
    function Qc(I) {
      if (l.value) return;
      ct();
      const v = {
        id: crypto.randomUUID(),
        type: I.id,
        typeVersion: I.version || 1,
        name: I.name,
        position: [
          250 + s.value.nodes.length % 4 * 240,
          180 + Math.floor(s.value.nodes.length / 4) * 170
        ],
        parameters: {}
      };
      s.value.nodes.push(v), a.value = v.id, dt();
    }
    function ed(I) {
      if (l.value) return;
      ct();
      const v = (s.value.connections[I.source] ??= { main: [] }).main, w = Number(I.sourceHandle || 0);
      for (; v.length <= w; ) v.push([]);
      v[w].some((K) => K.node === I.target) || v[w].push({ node: I.target, type: "main", index: 0 }), dt();
    }
    function td({ edge: I }) {
      if (!l.value) {
        ct();
        for (const v of Object.values(s.value.connections))
          v.main = v.main.map(
            (w) => w.filter(
              (K) => !(I.source === Object.keys(s.value.connections).find(
                (Ce) => s.value.connections[Ce] === v
              ) && K.node === I.target && String(v.main.indexOf(w)) === I.sourceHandle)
            )
          );
        dt();
      }
    }
    function Ls() {
      if (l.value || !d.value) return;
      ct();
      const I = a.value;
      s.value.nodes = s.value.nodes.filter((v) => v.id !== I), delete s.value.connections[I];
      for (const v of Object.values(s.value.connections))
        v.main = v.main.map((w) => w.filter((K) => K.node !== I));
      a.value = "", dt();
    }
    function nd() {
      if (l.value || !d.value) return;
      ct();
      const I = yn(d.value);
      I.id = crypto.randomUUID(), I.name += t(" · копия"), I.position = [I.position[0] + 40, I.position[1] + 120], s.value.nodes.push(I), a.value = I.id, dt();
    }
    function od({ node: I }) {
      if (l.value) return;
      ct();
      const v = s.value.nodes.find((w) => w.id === I.id);
      v.position = [I.position.x, I.position.y], dt();
    }
    function id({ node: I }) {
      a.value = I.id, Y.value = null, N.value = Pe(d.value?.parameters || {}), Ft();
    }
    function rd() {
      p(() => {
        const I = JSON.parse(N.value);
        if (!I || Array.isArray(I) || typeof I != "object")
          throw Error(t("Ожидается объект JSON"));
        ct(), d.value.parameters = I, dt();
      });
    }
    async function Fs() {
      Z.value = !0, await p(async () => {
        const I = await ge(
          `admin/workflow-inputs?${new URLSearchParams({ q: g.value, type: y.value })}`
        );
        k.value = I.items;
      }), Z.value = !1;
    }
    Te([g, y], () => {
      clearTimeout(ie), ie = setTimeout(Fs, 250);
    });
    async function sd() {
      E.value = !0, M.value = null, $.value = Ze.value[0]?.id || "", await Fs();
    }
    async function ld() {
      M.value && (c.value = !0, await p(async () => {
        l.value || await Tt();
        const I = await ge(
          `admin/workflows/${r.value.id}/simulate`,
          {
            method: "POST",
            body: JSON.stringify({
              graph: s.value,
              start_node: $.value,
              object_type: M.value.object_type,
              object_id: M.value.id,
              request_id: crypto.randomUUID()
            })
          }
        );
        E.value = !1, l.value = await ge(`admin/workflow-runs/${I.id}`), s.value = yn(l.value.graph), S.value = "history", Ft();
      }), c.value = !1);
    }
    async function qo() {
      if (!l.value) return;
      const I = l.value.id;
      try {
        const v = await ge(`admin/workflow-runs/${I}`);
        l.value?.id === I && (l.value = v);
      } catch (v) {
        u.value = v.message;
      }
    }
    async function Us(I) {
      await p(async () => {
        await ge(`admin/workflow-runs/${l.value.id}/${I}`, {
          method: "POST",
          body: "{}"
        }), await qo();
      });
    }
    async function ad() {
      T.value = Pe({
        date: null,
        source: { id: "application", kind: "manual" },
        sender: null,
        participants: [],
        title: "Проверка шага",
        original: {},
        context: {}
      }), ce.value = !0;
    }
    async function ud() {
      await p(async () => {
        await Tt();
        const I = await ge(
          `admin/workflows/${r.value.id}/steps/${a.value}/simulate`,
          {
            method: "POST",
            body: JSON.stringify({ input: JSON.parse(T.value) })
          }
        );
        ce.value = !1, await Ut(r.value.id, I.id, { inspector: "history" });
      });
    }
    async function Gs(I) {
      await p(async () => {
        await ge(`admin/workflow-steps/${be.value.id}/resolve`, {
          method: "POST",
          body: JSON.stringify({
            resolution: I,
            ...I === "performed" ? { output: JSON.parse(A.value) } : {}
          })
        }), await qo();
      });
    }
    async function cd() {
      await p(async () => {
        await ge(`admin/workflow-runs/${l.value.id}/discard-sandbox`, {
          method: "POST",
          body: JSON.stringify({ include_children: !0 })
        }), await qo();
      });
    }
    async function dd() {
      await p(async () => {
        const I = r.value.id;
        await Ut(I), Ft();
      });
    }
    function hr(I) {
      if (l.value) return;
      const v = I === "undo" ? Se : ae, w = I === "undo" ? ae : Se;
      v.length && (w.push(JSON.stringify(s.value)), re = !0, s.value = JSON.parse(v.pop()), re = !1, dt());
    }
    function Ys(I) {
      !document.getElementById("workflows")?.classList.contains("active") || I.target.closest("input,textarea,select,[contenteditable]") || ((I.metaKey || I.ctrlKey) && I.key.toLowerCase() === "z" ? (I.preventDefault(), hr(I.shiftKey ? "redo" : "undo")) : (I.key === "Delete" || I.key === "Backspace") && Ls());
    }
    async function fd() {
      await p(async () => {
        await Tt();
        const I = await ge(`admin/workflows/${r.value.id}/export`), v = new Blob([Pe(I)], { type: "application/json" }), w = URL.createObjectURL(v), K = document.createElement("a");
        K.href = w, K.download = "workflow.improver.json", K.click(), URL.revokeObjectURL(w);
      });
    }
    async function pr() {
      await p(async () => {
        W.value = await ge("admin/workflow-imports/check", {
          method: "POST",
          body: JSON.stringify({
            package: J.value,
            mapping: P.value
          })
        }), P.value = W.value.mapping;
      });
    }
    async function hd(I) {
      await p(async () => {
        const v = I.target.files[0];
        if (v) {
          if (v.size > 2 * 1024 * 1024) throw Error(t("Слишком большой файл"));
          J.value = JSON.parse(await v.text()), P.value = { plugins: {}, bindings: {} }, W.value = null, await pr();
        }
      }), I.target.value = "";
    }
    async function pd() {
      await p(async () => {
        c.value = !0;
        const I = await ge("admin/workflow-imports", {
          method: "POST",
          body: JSON.stringify({
            package: J.value,
            mapping: P.value
          })
        });
        J.value = null, W.value = null, await On(), await Ut(I.id);
      }), c.value = !1;
    }
    return Te(S, Ft), Te(be, () => {
      A.value = Pe(be.value?.input || {});
    }), Te(a, () => {
      N.value = Pe(d.value?.parameters || {}), Ft();
    }), Ht(async () => {
      await p(async () => {
        await On();
        const I = await ge("admin/workflow-session");
        Ne = !0, I.definition_id && I.run_id ? (await Ut(I.definition_id, I.run_id, I.view || {}), (I.run_id || location.hash === "#workflows") && ro()) : location.hash === "#workflows" && ro();
      }), window.addEventListener("pagehide", zs), ee = setInterval(qo, 1500), document.addEventListener("keydown", Ys), document.querySelector('[data-panel="workflows"]')?.addEventListener("click", () => {
        document.body.classList.add("workflow-settings"), r.value || On().catch((I) => u.value = I.message);
      });
    }), Qi(() => {
      window.removeEventListener("pagehide", zs), clearInterval(ee), clearTimeout(ie), clearTimeout(le), clearTimeout(we), document.removeEventListener("keydown", Ys);
    }), (I, v) => (D(), z("div", {
      class: Qe(["wf-app", { "wf-editing": r.value }])
    }, [
      C("input", {
        ref_key: "importInput",
        ref: oe,
        class: "wf-file-input",
        type: "file",
        accept: ".json,application/json",
        "aria-label": "Выбрать файл процесса",
        onChange: hd
      }, null, 544),
      u.value ? (D(), z("div", X_, [
        Re(ne(u.value), 1),
        C("button", {
          onClick: v[0] || (v[0] = (w) => u.value = ""),
          "aria-label": "Закрыть"
        }, "×")
      ])) : he("", !0),
      r.value ? (D(), z(pe, { key: 2 }, [
        C("header", Q_, [
          C("button", { onClick: Jc }, "← Список"),
          Je(C("input", {
            "onUpdate:modelValue": v[2] || (v[2] = (w) => r.value.name = w),
            disabled: !!l.value,
            "aria-label": "Название процесса",
            onChange: dt
          }, null, 40, ew), [
            [It, r.value.name]
          ]),
          l.value ? he("", !0) : (D(), z("label", tw, [
            Je(C("input", {
              type: "checkbox",
              "onUpdate:modelValue": v[3] || (v[3] = (w) => r.value.enabled = w),
              disabled: r.value.fallback,
              onChange: dt
            }, null, 40, nw), [
              [kl, r.value.enabled]
            ]),
            v[44] || (v[44] = Re("Включён", -1))
          ])),
          C("small", null, ne(f.value), 1),
          r.value.runs?.length ? Je((D(), z("select", {
            key: 1,
            "onUpdate:modelValue": v[4] || (v[4] = (w) => G.value = w),
            "aria-label": "История запусков",
            onChange: v[5] || (v[5] = (w) => G.value && Ut(r.value.id, G.value, { inspector: "history" }))
          }, [
            v[45] || (v[45] = C("option", { value: "" }, "История запусков", -1)),
            (D(!0), z(pe, null, ze(r.value.runs, (w) => (D(), z("option", {
              key: w.id,
              value: w.id
            }, ne(w.mode === "simulation" ? "Симуляция" : "Рабочий") + " · " + ne(me(w.state)) + " · " + ne(new Date(w.created_at).toLocaleString()), 9, ow))), 128))
          ], 544)), [
            [xn, G.value]
          ]) : he("", !0),
          l.value ? he("", !0) : (D(), z(pe, { key: 2 }, [
            C("button", {
              onClick: v[6] || (v[6] = (w) => Tt()),
              disabled: c.value
            }, "Сохранить", 8, iw),
            C("button", {
              onClick: Zc,
              disabled: c.value
            }, " Опубликовать ", 8, rw)
          ], 64)),
          C("button", {
            class: "primary",
            onClick: sd,
            disabled: c.value
          }, ne(l.value ? "Новая симуляция" : "Симуляция"), 9, sw),
          !l.value && !r.value.builtin && !r.value.owner_plugin_id && !r.value.deleted_at ? (D(), z("button", {
            key: 3,
            onClick: v[7] || (v[7] = (w) => X.value = !0),
            disabled: c.value
          }, " Удалить процесс", 8, lw)) : he("", !0),
          l.value ? (D(), z("button", {
            key: 4,
            onClick: dd
          }, "Выйти из отладки")) : he("", !0)
        ]),
        X.value ? (D(), z("div", aw, [
          C("p", null, " Удалить процесс «" + ne(r.value.name) + "»? Новые объекты больше не будут запускать этот процесс. История сохранится. ", 1),
          C("button", {
            onClick: jc,
            disabled: c.value
          }, "Удалить", 8, uw),
          C("button", {
            onClick: v[8] || (v[8] = (w) => X.value = !1),
            disabled: c.value
          }, "Отмена", 8, cw)
        ])) : he("", !0),
        !l.value && r.value.pending_update ? (D(), z("details", dw, [
          C("summary", null, " Обновление процесса · " + ne(r.value.pending_update.version), 1),
          v[50] || (v[50] = C("p", null, " Выберите версию для конфликтующих изменений. Рабочий процесс остаётся прежним до применения слияния; неопубликованные правки сохраняются в черновике. ", -1)),
          (D(!0), z(pe, null, ze(r.value.pending_update.conflicts, (w) => (D(), z("div", {
            key: w.path,
            class: "wf-merge-conflict"
          }, [
            C("strong", null, ne(Wc(w)), 1),
            w.reason.startsWith("invalid_graph:") ? (D(), z("p", fw, " Выбранные изменения нарушают структуру графа. Выберите свою версию графа целиком или граф из обновления. Остальные настройки процесса сохраняются. ")) : he("", !0),
            C("div", hw, [
              C("div", null, [
                v[46] || (v[46] = Re(" Исходная версия ", -1)),
                C("pre", null, ne(Pe(w.base)), 1)
              ]),
              C("div", null, [
                v[47] || (v[47] = Re(" Ваши изменения ", -1)),
                C("pre", null, ne(Pe(w.local)), 1)
              ]),
              C("div", null, [
                v[48] || (v[48] = Re(" Обновление ", -1)),
                C("pre", null, ne(Pe(w.incoming)), 1)
              ])
            ]),
            Je(C("select", {
              "onUpdate:modelValue": (K) => q.value[w.path] = K,
              disabled: c.value,
              onChange: Xc,
              "aria-label": w.path
            }, [...v[49] || (v[49] = [
              C("option", { value: void 0 }, "Выберите версию", -1),
              C("option", { value: "local" }, "Оставить свои изменения", -1),
              C("option", { value: "incoming" }, "Принять обновление", -1)
            ])], 40, pw), [
              [xn, q.value[w.path]]
            ])
          ]))), 128)),
          C("button", {
            onClick: Yc,
            disabled: c.value
          }, " Обновить сравнение ", 8, gw),
          r.value.pending_update.unresolved ? (D(), z("p", vw, " Осталось выбрать: " + ne(r.value.pending_update.unresolved), 1)) : he("", !0),
          C("button", {
            onClick: Kc,
            disabled: c.value || r.value.pending_update.unresolved > 0
          }, " Применить слияние ", 8, mw)
        ])) : he("", !0),
        l.value ? (D(), z("div", yw, [
          C("strong", null, ne(l.value.mode === "simulation" ? "Симуляция" : "Рабочий запуск") + " · " + ne(me(l.value.state)), 1),
          l.value.mode === "simulation" ? (D(), z("span", _w, "Рабочие объекты и очереди отправки изолированы от этого запуска.")) : he("", !0),
          v[51] || (v[51] = C("a", { href: "/app/#tab=review" }, "Открыть Review ↗", -1)),
          l.value.state === "FAILED" ? (D(), z("button", {
            key: 1,
            onClick: v[9] || (v[9] = (w) => Us("resume"))
          }, " Продолжить с ошибочного шага")) : he("", !0),
          ["COMPLETED", "CANCELLED", "REJECTED"].includes(l.value.state) ? he("", !0) : (D(), z("button", {
            key: 2,
            onClick: v[10] || (v[10] = (w) => Us("cancel"))
          }, " Остановить "))
        ])) : he("", !0),
        l.value?.mode === "simulation" ? (D(), z("div", ww, [
          C("button", { onClick: cd }, " Остановить симуляцию и удалить тестовые данные"),
          v[52] || (v[52] = C("small", null, "История и снимки шагов сохраняются.", -1))
        ])) : he("", !0),
        C("div", bw, [
          l.value ? he("", !0) : (D(), z("aside", xw, [
            v[54] || (v[54] = C("h3", null, "Компоненты", -1)),
            Je(C("input", {
              "onUpdate:modelValue": v[11] || (v[11] = (w) => V.value = w),
              type: "search",
              placeholder: "Поиск шага"
            }, null, 512), [
              [It, V.value]
            ]),
            (D(!0), z(pe, null, ze(x.value, (w) => (D(), z("button", {
              key: w.id,
              onClick: (K) => Qc(w)
            }, [
              C("img", {
                src: w.icon,
                alt: ""
              }, null, 8, Ew),
              C("span", null, ne(w.name), 1),
              v[53] || (v[53] = C("span", null, "＋", -1))
            ], 8, Sw))), 128)),
            C("div", Cw, [
              C("button", { onClick: fd }, "Экспорт"),
              C("button", {
                onClick: v[12] || (v[12] = (w) => oe.value.click())
              }, "Импорт"),
              C("button", {
                onClick: v[13] || (v[13] = (w) => hr("undo"))
              }, "↶"),
              C("button", {
                onClick: v[14] || (v[14] = (w) => hr("redo"))
              }, "↷")
            ])
          ])),
          C("div", Nw, [
            Me(se(K0), {
              nodes: mn.value,
              edges: Zo.value,
              "min-zoom": 0.15,
              "max-zoom": 2,
              "nodes-connectable": !l.value,
              "delete-key-code": null,
              "fit-view-on-init": "",
              onConnect: ed,
              onNodeClick: id,
              onNodeDragStop: od,
              onEdgeDoubleClick: td,
              onMoveEnd: Ft
            }, {
              "node-workflow": yt((w) => [
                Me(z_, Ks(Ur(w)), null, 16)
              ]),
              "edge-workflow": yt((w) => [
                Me(W_, Ks(Ur(w)), null, 16)
              ]),
              default: yt(() => [
                Me(se(o_), {
                  "pattern-color": "#adb7c5",
                  gap: 20
                }),
                Me(se(D_), { "show-interactive": !1 }),
                Me(L_, { id: "workflow-arrow" })
              ]),
              _: 1
            }, 8, ["nodes", "edges", "nodes-connectable"])
          ]),
          C("aside", kw, [
            C("nav", null, [
              C("button", {
                onClick: v[15] || (v[15] = (w) => S.value = "parameters"),
                class: Qe({ active: S.value === "parameters" })
              }, ne(l.value ? "Данные шага" : "Свойства"), 3),
              l.value ? (D(), z("button", {
                key: 0,
                onClick: v[16] || (v[16] = (w) => S.value = "history"),
                class: Qe({ active: S.value === "history" })
              }, " История", 2)) : he("", !0),
              l.value ? (D(), z("button", {
                key: 1,
                onClick: v[17] || (v[17] = (w) => S.value = "context"),
                class: Qe({ active: S.value === "context" })
              }, " Контекст ", 2)) : he("", !0)
            ]),
            S.value === "parameters" ? (D(), z(pe, { key: 0 }, [
              d.value ? (D(), z(pe, { key: 0 }, [
                C("h3", null, [
                  C("img", {
                    src: h.value[d.value.type]?.icon,
                    alt: ""
                  }, null, 8, Tw),
                  Re(ne(d.value.name), 1)
                ]),
                be.value ? (D(), z("p", {
                  key: 0,
                  class: Qe({ "wf-error": be.value.error })
                }, ne(me(be.value.state)) + " · попыток: " + ne(be.value.attempts) + " " + ne(be.value.error), 3)) : he("", !0),
                l.value ? (D(), z(pe, { key: 2 }, [
                  be.value?.state === "WAITING_EFFECT" ? (D(), z("section", ob, [
                    v[81] || (v[81] = C("h3", null, "Проверьте результат во внешней системе", -1)),
                    v[82] || (v[82] = C("p", null, " Повтор возможен после подтверждения, что действие не было выполнено. ", -1)),
                    C("button", {
                      onClick: v[28] || (v[28] = (w) => Gs("not_performed"))
                    }, " Действие не выполнено — повторить"),
                    C("label", null, [
                      v[80] || (v[80] = Re("Подтверждённый выходной конверт", -1)),
                      Je(C("textarea", {
                        "onUpdate:modelValue": v[29] || (v[29] = (w) => A.value = w)
                      }, null, 512), [
                        [It, A.value]
                      ])
                    ]),
                    C("button", {
                      onClick: v[30] || (v[30] = (w) => Gs("performed"))
                    }, " Действие выполнено — сохранить результат ")
                  ])) : he("", !0),
                  C("details", ib, [
                    v[83] || (v[83] = C("summary", null, "Вход", -1)),
                    C("pre", null, ne(Pe(tt.value.input)), 1)
                  ]),
                  C("details", rb, [
                    v[84] || (v[84] = C("summary", null, "Выход", -1)),
                    C("pre", null, ne(Pe(tt.value.output)), 1)
                  ]),
                  C("details", sb, [
                    v[85] || (v[85] = C("summary", null, "Изменения", -1)),
                    (D(!0), z(pe, null, ze(tt.value.changes, (w, K) => (D(), z("div", {
                      key: K,
                      class: "wf-change"
                    }, [
                      C("code", null, ne(w.path), 1),
                      C("del", null, [
                        C("pre", null, ne(Pe(w.before)), 1)
                      ]),
                      C("ins", null, [
                        C("pre", null, ne(Pe(w.after)), 1)
                      ])
                    ]))), 128))
                  ])
                ], 64)) : (D(), z(pe, { key: 1 }, [
                  C("label", null, [
                    v[55] || (v[55] = Re("Название", -1)),
                    Je(C("input", {
                      "onUpdate:modelValue": v[18] || (v[18] = (w) => d.value.name = w),
                      onChange: dt
                    }, null, 544), [
                      [It, d.value.name]
                    ])
                  ]),
                  C("p", Mw, ne(d.value.id), 1),
                  d.value.type === "core.set" ? (D(), z("p", Iw, " values: поля context.* и значения. Ссылка на входное поле: =context.имя ")) : he("", !0),
                  d.value.type === "core.condition" ? (D(), z("p", $w, " path, operator (equals, contains, exists, greater), value ")) : he("", !0),
                  d.value.type === "core.trigger" ? (D(), z("p", Pw, ne(d.value.parameters.action ? "Процесс запускается кнопкой в карточке подходящего объекта." : "При появлении объекта выбранного типа связанные процессы запускаются параллельно."), 1)) : he("", !0),
                  d.value.type === "core.review" ? (D(), z("p", Aw, " title и description: запрос пользователю ")) : he("", !0),
                  d.value.type === "core.optional" ? (D(), z(pe, { key: 4 }, [
                    C("label", null, [
                      v[57] || (v[57] = Re("Установленный компонент", -1)),
                      C("select", {
                        onChange: v[19] || (v[19] = (w) => _(w.target.value))
                      }, [
                        v[56] || (v[56] = C("option", { value: "" }, " Выберите компонент или задайте ID ниже ", -1)),
                        (D(!0), z(pe, null, ze(i.value, (w, K) => (D(), z("option", {
                          key: K,
                          value: K
                        }, ne(w.name) + " · " + ne(w.package_id) + " / " + ne(w.component_id), 9, Dw))), 128))
                      ], 32)
                    ]),
                    v[58] || (v[58] = C("p", { class: "wf-hint" }, " Если плагин или компонент недоступен, используется выход «Пропущено», а без его подключения — «Далее». Ошибки доступного компонента обрабатываются обычным способом. ", -1))
                  ], 64)) : he("", !0),
                  (D(!0), z(pe, null, ze(m.value, ([w, K]) => (D(), z("div", { key: w }, [
                    C("label", null, [
                      Re(ne(K.title || w), 1),
                      K.enum ? (D(), z("select", {
                        key: 0,
                        "aria-label": K.title || w,
                        value: d.value.parameters[w],
                        onChange: (Ce) => xe(w, K, Ce.target.value)
                      }, [
                        v[59] || (v[59] = C("option", { value: "" }, "Не задано", -1)),
                        (D(!0), z(pe, null, ze(K.enum, (Ce) => (D(), z("option", {
                          key: Ce,
                          value: Ce
                        }, ne(K.enumNames?.[Ce] || Ce), 9, Rw))), 128))
                      ], 40, Ow)) : K.type === "boolean" ? (D(), z("input", {
                        key: 1,
                        type: "checkbox",
                        checked: d.value.parameters[w],
                        onChange: (Ce) => xe(w, K, Ce.target.checked)
                      }, null, 40, Vw)) : K.format === "textarea" ? (D(), z("textarea", {
                        key: 2,
                        value: te(w, K),
                        onChange: (Ce) => xe(w, K, Ce.target.value)
                      }, null, 40, Bw)) : ["string", "number", "integer"].includes(K.type) ? (D(), z("input", {
                        key: 3,
                        type: K.type === "string" ? "text" : "number",
                        value: te(w, K),
                        onChange: (Ce) => xe(w, K, Ce.target.value)
                      }, null, 40, zw)) : (D(), z("textarea", {
                        key: 4,
                        value: te(w, K),
                        spellcheck: "false",
                        onChange: (Ce) => xe(w, K, Ce.target.value)
                      }, null, 40, Hw))
                    ])
                  ]))), 128)),
                  d.value.type === "core.trigger" ? (D(), z("section", Lw, [
                    C("label", null, [
                      C("input", {
                        type: "checkbox",
                        checked: !!d.value.parameters.action,
                        onChange: v[20] || (v[20] = (w) => B(w.target.checked))
                      }, null, 40, Fw),
                      v[60] || (v[60] = Re("Кнопка действия на объекте", -1))
                    ]),
                    d.value.parameters.action ? (D(), z(pe, { key: 0 }, [
                      C("label", null, [
                        v[61] || (v[61] = Re("Код действия", -1)),
                        Je(C("input", {
                          "aria-label": "Код действия",
                          "onUpdate:modelValue": v[21] || (v[21] = (w) => d.value.parameters.action.id = w),
                          onChange: O
                        }, null, 544), [
                          [It, d.value.parameters.action.id]
                        ])
                      ]),
                      C("label", null, [
                        v[62] || (v[62] = Re("Текст кнопки", -1)),
                        Je(C("input", {
                          "aria-label": "Текст кнопки",
                          "onUpdate:modelValue": v[22] || (v[22] = (w) => d.value.parameters.action.label = w),
                          onChange: O
                        }, null, 544), [
                          [It, d.value.parameters.action.label]
                        ])
                      ]),
                      v[69] || (v[69] = C("h4", null, "Условия показа кнопки", -1)),
                      v[70] || (v[70] = C("p", { class: "wf-hint" }, " Все условия должны выполниться. Они повторно проверяются при нажатии. Без условий кнопка доступна для всех объектов выбранного типа. ", -1)),
                      v[71] || (v[71] = C("p", { class: "wf-hint" }, " Поля: title — тема, creator — создатель, original.status — статус, original.* — другие данные объекта. Для создателя выберите «Это я». ", -1)),
                      (D(!0), z(pe, null, ze(d.value.parameters.action.checks || [], (w, K) => (D(), z("div", {
                        key: K,
                        class: "wf-action-check"
                      }, [
                        C("label", null, [
                          v[63] || (v[63] = Re("Поле", -1)),
                          Je(C("input", {
                            "aria-label": "Поле условия",
                            "onUpdate:modelValue": (Ce) => w.path = Ce,
                            onChange: O,
                            list: "workflow-action-fields"
                          }, null, 40, Uw), [
                            [It, w.path]
                          ])
                        ]),
                        C("label", null, [
                          v[64] || (v[64] = Re("Проверка", -1)),
                          Je(C("select", {
                            "aria-label": "Проверка условия",
                            "onUpdate:modelValue": (Ce) => w.operator = Ce,
                            onChange: O
                          }, [
                            (D(), z(pe, null, ze(b, ([Ce, _n]) => C("option", {
                              key: Ce,
                              value: Ce
                            }, ne(_n), 9, Yw)), 64))
                          ], 40, Gw), [
                            [xn, w.operator]
                          ])
                        ]),
                        [
                          "exists",
                          "not_exists",
                          "is_me",
                          "in",
                          "not_in"
                        ].includes(w.operator) ? he("", !0) : (D(), z("label", Ww, [
                          v[66] || (v[66] = Re("Тип значения", -1)),
                          C("select", {
                            "aria-label": "Тип значения условия",
                            value: typeof w.value,
                            onChange: (Ce) => j(w, Ce.target.value)
                          }, [...v[65] || (v[65] = [
                            C("option", { value: "string" }, "Текст", -1),
                            C("option", { value: "number" }, "Число", -1),
                            C("option", { value: "boolean" }, " Да / нет (true / false) ", -1),
                            C("option", { value: "object" }, "JSON", -1)
                          ])], 40, Xw)
                        ])),
                        ["exists", "not_exists", "is_me"].includes(
                          w.operator
                        ) ? he("", !0) : (D(), z("label", Kw, [
                          v[67] || (v[67] = Re("Значение", -1)),
                          C("input", {
                            "aria-label": "Значение условия",
                            value: ["in", "not_in"].includes(w.operator) || typeof w.value == "object" ? Pe(w.value) : w.value,
                            onChange: (Ce) => H(w, Ce.target.value)
                          }, null, 40, jw)
                        ])),
                        ["exists", "not_exists", "is_me"].includes(
                          w.operator
                        ) ? he("", !0) : (D(), z("label", Zw, [
                          Je(C("input", {
                            type: "checkbox",
                            "onUpdate:modelValue": (Ce) => w.ignore_case = Ce,
                            onChange: O
                          }, null, 40, qw), [
                            [kl, w.ignore_case]
                          ]),
                          v[68] || (v[68] = Re("Без учёта регистра", -1))
                        ])),
                        C("button", {
                          onClick: (Ce) => U(K)
                        }, " Удалить условие ", 8, Jw)
                      ]))), 128)),
                      v[72] || (v[72] = dl('<datalist id="workflow-action-fields"><option value="title"></option><option value="creator"></option><option value="original.status"></option><option value="original.priority"></option><option value="source.id"></option><option value="sender.address"></option></datalist>', 1)),
                      C("button", { onClick: R }, "Добавить условие")
                    ], 64)) : he("", !0)
                  ])) : he("", !0),
                  C("label", null, [
                    v[73] || (v[73] = Re("Параметры JSON", -1)),
                    Je(C("textarea", {
                      "onUpdate:modelValue": v[23] || (v[23] = (w) => N.value = w),
                      spellcheck: "false"
                    }, null, 512), [
                      [It, N.value]
                    ])
                  ]),
                  C("button", { onClick: rd }, "Применить параметры"),
                  C("details", null, [
                    v[79] || (v[79] = C("summary", null, "Выполнение и ошибки", -1)),
                    C("label", null, [
                      v[74] || (v[74] = Re("Число попыток", -1)),
                      C("input", {
                        type: "number",
                        min: "1",
                        max: "8",
                        value: d.value.settings?.max_attempts || d.value.parameters?.max_attempts || 3,
                        onChange: v[24] || (v[24] = (w) => ut("max_attempts", Number(w.target.value)))
                      }, null, 40, Qw)
                    ]),
                    C("label", null, [
                      v[76] || (v[76] = Re("После ошибки", -1)),
                      C("select", {
                        value: d.value.settings?.on_error || d.value.parameters?.on_error || "stop",
                        onChange: v[25] || (v[25] = (w) => ut("on_error", w.target.value))
                      }, [...v[75] || (v[75] = [
                        C("option", { value: "stop" }, "Остановить процесс", -1),
                        C("option", { value: "branch" }, "Перейти по ветке ошибки", -1),
                        C("option", { value: "continue" }, " Продолжить (необязательный шаг) ", -1)
                      ])], 40, eb)
                    ]),
                    C("label", null, [
                      C("input", {
                        type: "checkbox",
                        checked: d.value.settings?.optional,
                        onChange: v[26] || (v[26] = (w) => ut("optional", w.target.checked))
                      }, null, 40, tb),
                      v[77] || (v[77] = Re("Необязательный шаг", -1))
                    ]),
                    C("label", null, [
                      C("input", {
                        type: "checkbox",
                        checked: d.value.settings?.require_review,
                        onChange: v[27] || (v[27] = (w) => ut("require_review", w.target.checked))
                      }, null, 40, nb),
                      v[78] || (v[78] = Re("Подтверждение внешнего действия", -1))
                    ])
                  ]),
                  C("button", { onClick: ad }, "Проверить этот шаг"),
                  C("div", { class: "wf-node-actions" }, [
                    C("button", { onClick: nd }, "Дублировать"),
                    C("button", { onClick: Ls }, "Удалить шаг")
                  ])
                ], 64))
              ], 64)) : (D(), z("p", lb, "Выберите шаг на схеме"))
            ], 64)) : S.value === "history" ? (D(), z(pe, { key: 1 }, [
              v[86] || (v[86] = C("h3", null, "История движения", -1)),
              (D(!0), z(pe, null, ze(l.value.history, (w, K) => (D(), z("button", {
                key: w.id,
                class: Qe(["wf-history-item", { active: Y.value === K }]),
                onClick: (Ce) => {
                  Y.value = K, a.value = w.node_id, S.value = "parameters";
                }
              }, [
                C("time", null, ne(new Date(w.created_at).toLocaleTimeString()), 1),
                C("strong", null, ne(s.value.nodes.find((Ce) => Ce.id === w.node_id)?.name || w.kind), 1),
                C("span", null, ne(w.kind === "transition" ? `${vt(w.data.from)} → ${vt(w.data.to)}` : me(w.kind.toUpperCase())), 1),
                w.data.changes?.length ? (D(), z("small", ub, "Изменений: " + ne(w.data.changes.length), 1)) : he("", !0)
              ], 10, ab))), 128)),
              l.value.children.length ? (D(), z("h3", cb, "Дочерние процессы")) : he("", !0),
              (D(!0), z(pe, null, ze(l.value.children, (w) => (D(), z("button", {
                key: w.id,
                onClick: (K) => Ut(w.definition_id, w.id)
              }, ne(w.object_type) + " · " + ne(me(w.state)), 9, db))), 128))
            ], 64)) : (D(), z(pe, { key: 2 }, [
              v[87] || (v[87] = C("h3", null, "Текущий контекст", -1)),
              C("pre", null, ne(Pe(l.value.output.context)), 1),
              v[88] || (v[88] = C("h3", null, "История изменений контекста", -1)),
              (D(!0), z(pe, null, ze(l.value.history, (w) => (D(), z(pe, {
                key: w.id
              }, [
                w.data.changes?.some((K) => K.path.startsWith("/context")) ? (D(), z("div", fb, [
                  C("strong", null, ne(vt(w.node_id)) + " · " + ne(new Date(w.created_at).toLocaleTimeString()), 1),
                  (D(!0), z(pe, null, ze(w.data.changes.filter(
                    (K) => K.path.startsWith("/context")
                  ), (K, Ce) => (D(), z("div", {
                    key: Ce,
                    class: "wf-change"
                  }, [
                    C("code", null, ne(K.path), 1),
                    C("del", null, [
                      C("pre", null, ne(Pe(K.before)), 1)
                    ]),
                    C("ins", null, [
                      C("pre", null, ne(Pe(K.after)), 1)
                    ])
                  ]))), 128))
                ])) : he("", !0)
              ], 64))), 128))
            ], 64))
          ])
        ])
      ], 64)) : (D(), z(pe, { key: 1 }, [
        C("header", K_, [
          v[42] || (v[42] = C("div", null, [
            C("h2", null, "Процессы"),
            C("p", null, "Процессы обработки событий и действий на объектах")
          ], -1)),
          C("div", j_, [
            C("button", {
              onClick: v[1] || (v[1] = (w) => oe.value.click())
            }, "Импортировать процесс"),
            C("button", {
              class: "primary",
              onClick: qc
            }, "Создать процесс")
          ])
        ]),
        C("div", Z_, [
          (D(!0), z(pe, null, ze(n.value, (w) => (D(), z("button", {
            key: w.id,
            class: "wf-list-item",
            onClick: (K) => Ut(w.id)
          }, [
            C("span", null, [
              C("strong", null, ne(w.name), 1),
              C("small", null, ne(w.description), 1)
            ]),
            C("span", null, [
              Re(ne(w.enabled ? "Включён" : "Отключён") + " · " + ne(w.published_version ? `Версия ${w.published_version}` : "Черновик"), 1),
              C("small", null, ne(w.active_runs) + " активных запусков", 1),
              w.pending_update ? (D(), z("small", J_, "Обновление требует слияния")) : he("", !0)
            ]),
            v[43] || (v[43] = C("span", null, "→", -1))
          ], 8, q_))), 128))
        ])
      ], 64)),
      J.value ? (D(), z("div", hb, [
        C("section", pb, [
          C("header", null, [
            v[89] || (v[89] = C("h2", null, "Импорт процесса", -1)),
            C("button", {
              onClick: v[31] || (v[31] = (w) => {
                J.value = null, W.value = null;
              })
            }, " × ")
          ]),
          v[92] || (v[92] = C("p", null, " Импорт создаст новый отключённый черновик. Проверьте код JavaScript и выберите локальные подключения. ", -1)),
          W.value ? (D(), z(pe, { key: 0 }, [
            (D(!0), z(pe, null, ze(W.value.issues, (w) => (D(), z("p", {
              key: w,
              class: "wf-error"
            }, ne(w), 1))), 128)),
            (D(!0), z(pe, null, ze(W.value.optional_components || [], (w) => (D(), z("p", {
              key: w.node_id,
              class: "wf-hint"
            }, " Опционально: " + ne(w.package_id) + " / " + ne(w.component_id) + " — " + ne(w.available ? "доступен" : "будет пропущен") + " " + ne(w.error || ""), 1))), 128)),
            (D(!0), z(pe, null, ze(W.value.plugins, (w) => (D(), z("label", {
              key: w.dependency.id
            }, [
              Re(ne(w.dependency.package_id) + " / " + ne(w.dependency.component_id) + " · версия " + ne(w.dependency.component_version), 1),
              Je(C("select", {
                "onUpdate:modelValue": (K) => P.value.plugins[w.dependency.id] = K,
                onChange: pr
              }, [
                v[90] || (v[90] = C("option", { value: "" }, "Выберите установленный компонент", -1)),
                (D(!0), z(pe, null, ze(w.candidates, (K) => (D(), z("option", {
                  key: K.id,
                  value: K.id
                }, ne(K.label), 9, vb))), 128))
              ], 40, gb), [
                [xn, P.value.plugins[w.dependency.id]]
              ])
            ]))), 128)),
            (D(!0), z(pe, null, ze(W.value.bindings, (w) => (D(), z("label", {
              key: w.binding.id
            }, [
              Re(ne(w.binding.id) + " · " + ne(w.binding.source_type || w.binding.package_id), 1),
              Je(C("select", {
                "onUpdate:modelValue": (K) => P.value.bindings[w.binding.id] = K,
                onChange: pr
              }, [
                v[91] || (v[91] = C("option", { value: "" }, "Выберите локальное подключение", -1)),
                (D(!0), z(pe, null, ze(w.candidates, (K) => (D(), z("option", {
                  key: K.id,
                  value: K.id
                }, ne(K.label), 9, yb))), 128))
              ], 40, mb), [
                [xn, P.value.bindings[w.binding.id]]
              ])
            ]))), 128)),
            W.value.ready ? (D(), z("p", _b, " Проверка пройдена. Секреты, история и активные запуски не переносятся. ")) : he("", !0)
          ], 64)) : he("", !0),
          C("footer", null, [
            C("button", {
              onClick: v[32] || (v[32] = (w) => {
                J.value = null, W.value = null;
              })
            }, " Отмена"),
            C("button", {
              class: "primary",
              disabled: !W.value?.ready || c.value,
              onClick: pd
            }, " Импортировать черновик ", 8, wb)
          ])
        ])
      ])) : he("", !0),
      ce.value ? (D(), z("div", bb, [
        C("section", xb, [
          C("header", null, [
            v[93] || (v[93] = C("h2", null, "Проверка шага", -1)),
            C("button", {
              onClick: v[33] || (v[33] = (w) => ce.value = !1)
            }, "×")
          ]),
          v[94] || (v[94] = C("p", null, " Входной конверт JSON. Изменения выполняются в отдельной области симуляции. ", -1)),
          Je(C("textarea", {
            "onUpdate:modelValue": v[34] || (v[34] = (w) => T.value = w),
            spellcheck: "false",
            style: { "min-height": "350px" }
          }, null, 512), [
            [It, T.value]
          ]),
          C("footer", null, [
            C("button", {
              onClick: v[35] || (v[35] = (w) => ce.value = !1)
            }, "Отмена"),
            C("button", {
              class: "primary",
              onClick: ud
            }, "Проверить")
          ])
        ])
      ])) : he("", !0),
      E.value ? (D(), z("div", {
        key: 5,
        class: "wf-modal-backdrop",
        onClick: v[41] || (v[41] = Ah((w) => E.value = !1, ["self"]))
      }, [
        C("section", Sb, [
          C("header", null, [
            v[95] || (v[95] = C("h2", null, "Вход симуляции", -1)),
            C("button", {
              onClick: v[36] || (v[36] = (w) => E.value = !1)
            }, "×")
          ]),
          v[98] || (v[98] = C("p", null, " Выберите объект. Симуляция получит его снимок в отдельной области данных. ", -1)),
          C("label", null, [
            v[96] || (v[96] = Re("Стартовый узел", -1)),
            Je(C("select", {
              "onUpdate:modelValue": v[37] || (v[37] = (w) => $.value = w)
            }, [
              (D(!0), z(pe, null, ze(Ze.value, (w) => (D(), z("option", {
                key: w.id,
                value: w.id
              }, ne(w.name), 9, Eb))), 128))
            ], 512), [
              [xn, $.value]
            ])
          ]),
          C("div", Cb, [
            Je(C("select", {
              "onUpdate:modelValue": v[38] || (v[38] = (w) => y.value = w),
              "aria-label": "Вид объекта"
            }, [...v[97] || (v[97] = [
              dl('<option value="">Все объекты</option><option value="email">Письма</option><option value="message">Сообщения</option><option value="result">Результаты встреч</option><option value="merge_request">MR</option><option value="meeting">Встречи</option><option value="task">Задачи</option><option value="assignment">Поручения</option><option value="document">Документы</option><option value="thread">Переписки</option>', 10)
            ])], 512), [
              [xn, y.value]
            ]),
            Je(C("input", {
              "onUpdate:modelValue": v[39] || (v[39] = (w) => g.value = w),
              type: "search",
              placeholder: "Найти по теме или названию",
              autofocus: ""
            }, null, 512), [
              [It, g.value]
            ])
          ]),
          Z.value ? (D(), z("p", Nb, "Поиск…")) : he("", !0),
          C("div", kb, [
            (D(!0), z(pe, null, ze(k.value, (w) => (D(), z("button", {
              key: `${w.object_type}:${w.id}`,
              class: Qe({
                active: M.value?.id === w.id && M.value?.object_type === w.object_type
              }),
              onClick: (K) => M.value = w
            }, [
              C("strong", null, ne(w.title || "Без темы"), 1),
              C("small", null, ne(w.subtype) + " · " + ne(new Date(w.date).toLocaleString()), 1)
            ], 10, Tb))), 128)),
            !k.value.length && !Z.value ? (D(), z("p", Mb, "Подходящих объектов нет")) : he("", !0)
          ]),
          C("footer", null, [
            C("button", {
              onClick: v[40] || (v[40] = (w) => E.value = !1)
            }, "Отмена"),
            C("button", {
              class: "primary",
              disabled: !M.value || c.value,
              onClick: ld
            }, " Запустить симуляцию ", 8, Ib)
          ])
        ])
      ])) : he("", !0)
    ], 2));
  }
}, Sa = document.getElementById("workflow-editor");
Sa && Rh($b).mount(Sa);
