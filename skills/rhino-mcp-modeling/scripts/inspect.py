# Read-only Rhino 8 prerequisite check. Send the file contents as Python.
import json
import Rhino

doc = Rhino.RhinoDoc.ActiveDoc
assert doc is not None, 'Open a Rhino document first'
selected = []
for obj in doc.Objects.GetSelectedObjects(False, False):
    box = obj.Geometry.GetBoundingBox(True)
    selected.append(dict(name=obj.Attributes.Name,
                         part=obj.Attributes.GetUserString('part_id'),
                         valid=obj.Geometry.IsValid,
                         size=[box.Diagonal.X, box.Diagonal.Y, box.Diagonal.Z] if box.IsValid else None))
mcp_result = json.dumps(dict(name=doc.Name, units=str(doc.ModelUnitSystem),
                             tolerance=doc.ModelAbsoluteTolerance, selected=selected))
