# Rhino 8/9 IronPython. Only the headless document below may be edited.
import json
import clr
import Rhino
import System
from System.IO import Path, File
from System.Reflection import BindingFlags as BF
from System.Collections.Generic import Dictionary
from Rhino import RhinoDoc
from Rhino.DocObjects import ObjectAttributes
from Rhino.Geometry import Box, Plane, Interval, Transform, Point3d, Sphere

clr.AddReference('System.Text.Json')
from System.Text.Json import JsonDocument, JsonElement, JsonDocumentOptions

mod=next(x for x in System.AppDomain.CurrentDomain.GetAssemblies() if x.GetName().Name=='RhinoMcpPlugin')


def call(cls, method, *args):
    # Exercise the installed implementation on a supplied headless document.
    target = mod.GetType('RhinoMcpPlugin.' + cls)
    fn = target.GetMethod(method, BF.Static | BF.Public | BF.NonPublic)
    return fn.Invoke(None, System.Array[System.Object](args))


def attrs(name):
    a = ObjectAttributes()
    a.Name = name
    a.SetUserString('model_id', 'qa')
    a.SetUserString('part_id', name)
    a.SetUserString('instance_id', name + '-1')
    return a


def box(width, height):
    return Box(Plane.WorldXY, Interval(0, width), Interval(0, width), Interval(0, height)).ToBrep()


def fit(doc, a, b, gap=None):
    values = dict(model='qa', first=a + '-1', second=b + '-1')
    if gap is not None:
        values.update(axis='z', expected=gap, mode='gap', tolerance=0.01)
    args = Dictionary[System.String, JsonElement]()
    for key, value in values.items():
        parsed = JsonDocument.Parse(json.dumps(value), JsonDocumentOptions())
        args[key] = parsed.RootElement.Clone()
        parsed.Dispose()
    try:
        return json.loads(call('Exec.FitCheck', 'Check', doc, args))
    except Exception as exc:
        inner = getattr(getattr(exc, 'clsException', exc), 'InnerException', None)
        return {'error': str(inner.Message if inner is not None else exc)}


def check_undo(active):
    # Exercise Rhino's undo primitive on a disposable document only.
    doc = RhinoDoc.CreateHeadless(None)
    if not doc.IsHeadless or doc == active:
        raise Exception('Headless undo document required')
    try:
        doc.UndoRecordingEnabled = True
        previous = doc.BeginUndoRecord('QA prior geometry')
        if not previous:
            return False
        original = doc.Objects.AddPoint(Point3d.Origin)
        if not doc.EndUndoRecord(previous):
            return False
        current = doc.BeginUndoRecord('QA temporary geometry')
        if not current:
            return False
        added = doc.Objects.AddPoint(Point3d(1, 2, 3))
        markers = []

        def mark(sender, args):
            markers.append(True)

        def exists(guid):
            # Objects.Count may include deleted objects kept for redo.
            obj = doc.Objects.FindId(guid)
            return obj is not None and not obj.IsDeleted

        if not exists(original) or not exists(added):
            return False
        if not doc.AddCustomUndoEvent('QA marker', mark) or not doc.EndUndoRecord(current):
            return False
        return doc.Undo() and bool(markers) and exists(original) and not exists(added)
    finally:
        doc.Dispose()


def go():
    active = RhinoDoc.ActiveDoc
    before = (active.Modified, active.Objects.Count, active.Path)
    path = Path.Combine(Path.GetTempPath(), 'rhino-mcp-qa-' + System.Guid.NewGuid().ToString('N') + '.3dm')
    doc = None
    result = dict(headlessUndo=check_undo(active))
    try:
        doc = RhinoDoc.CreateHeadless(None)
        if not doc.IsHeadless or doc == active:
            raise Exception('Headless document required')
        doc.ModelAbsoluteTolerance = 0.001
        base = doc.Objects.AddBrep(box(10, 4), attrs('base'))
        index = doc.InstanceDefinitions.Add('qaBlock', '', Point3d.Origin, [box(8, 2)], [ObjectAttributes()])
        cover = doc.Objects.AddInstanceObject(index, Transform.Translation(0, 0, 5), attrs('cover'))
        if System.Guid.Empty in (base, cover):
            raise Exception('Could not create test geometry')
        for name in ('base', 'cover'):
            call('PartRevision', 'Record', doc, 'qa', name, 'step-' + name)
        if not doc.Write3dmFile(path, Rhino.FileIO.FileWriteOptions()):
            raise Exception('Temporary 3dm write failed')
        doc.Dispose()
        doc = None
        doc = RhinoDoc.OpenHeadless(path)
        if not doc.IsHeadless or doc == active:
            raise Exception('Cannot reopen headless document')
        key = call('PartRevision', 'FileKey', doc)
        for name in ('base', 'cover'):
            call('PartRevision', 'Verify', doc, key, 'qa', name, 'step-' + name)
        if mod.GetType('RhinoMcpPlugin.PartRevision').GetMethod('Export', BF.Static | BF.Public) is not None:
            for name in ('base', 'cover'):
                payload = call('PartRevision', 'Export', doc, 'qa', name, System.Int32(1))
                raw = System.Convert.FromBase64String(payload)
                archive = Rhino.FileIO.File3dm.FromByteArray(raw)
                try:
                    member = list(archive.Objects)[0]
                    bounds = member.Geometry.GetBoundingBox(True)
                    result['archive_' + name] = (archive.Objects.Count == 1 and member.Geometry.IsValid and
                        member.Attributes.GetUserString('instance_id') == name + '-1' and
                        abs(bounds.Min.Z - (5 if name == 'cover' else 0)) < 0.001 and
                        archive.Settings.ModelUnitSystem == doc.ModelUnitSystem)
                finally:
                    archive.Dispose()
        result['gap'] = fit(doc, 'base', 'cover', 1)
        result['mismatch'] = fit(doc, 'base', 'cover', 0)
        doc.Objects.AddBrep(box(10, 4), attrs('copy'))
        result['identical'] = fit(doc, 'base', 'copy')
        base = doc.Objects.Transform(base, Transform.Translation(0, 0, 1), True)
        result['contact'] = fit(doc, 'base', 'cover', 0)
        base = doc.Objects.Transform(base, Transform.Translation(0, 0, 1), True)
        result['overlap'] = fit(doc, 'base', 'cover', -1)
        base = doc.Objects.Transform(base, Transform.Translation(-1, -1, 2), True)
        result['inside'] = fit(doc, 'base', 'cover', -3)
        result['reverse'] = fit(doc, 'cover', 'base')
        for name, x in [('ball1', 0), ('ball2', 1.6)]:
            doc.Objects.AddBrep(Sphere(Point3d(x, x, 0), 1).ToBrep(), attrs(name))
        result['separate'] = fit(doc, 'ball1', 'ball2')
        try:
            call('PartRevision', 'Verify', doc, key, 'qa', 'base', 'step-base')
            result['drift'] = False
        except Exception as exc:
            result['drift'] = 'revision missing or changed' in str(exc.clsException.InnerException.Message)
    finally:
        if doc is not None and doc.IsHeadless:
            doc.Dispose()
        if File.Exists(path):
            File.Delete(path)
    result['clean'] = (not File.Exists(path) and active == RhinoDoc.ActiveDoc and
                       before == (active.Modified, active.Objects.Count, active.Path))
    return result


mcp_result=json.dumps(go())
