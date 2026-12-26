type Art = { canvas: HTMLCanvasElement; tint: number[] };
type Tile = { canvas: HTMLCanvasElement; x: number; y: number };
type Point = {
  x: number;
  y: number;
  tx: number;
  ty: number;
  dx: number;
  dy: number;
  delay: number;
  depth: number;
  ink?: Tile;
  end?: Tile;
};

const vertex = `#version 300 es
layout(location=0) in vec4 path;
layout(location=1) in vec4 motion;
layout(location=2) in vec4 tiles;
uniform vec2 size;
uniform float scale, time;
uniform int mode;
uniform vec4 box, crop;
out vec2 uv;
out float alpha;
void main() {
  vec2 pos;
  if (mode == 1) {
    float local = time - motion.z;
    float move = smoothstep(.12, .59, local);
    float burst = sin(3.14159265 * smoothstep(0., .61, local));
    pos = mix(path.xy, path.zw, move) + motion.xy * burst;
    uv = move > motion.w ? tiles.zw : tiles.xy;
    alpha = smoothstep(0., .12, local) * (1. - smoothstep(.6, .82, time)) * (.62 + .38 * motion.w);
    gl_PointSize = 11. * scale;
  } else {
    vec2 corner = vec2(gl_VertexID & 1, gl_VertexID >> 1);
    pos = box.xy + corner * box.zw;
    uv = crop.xy + corner * crop.zw;
    alpha = 1.;
  }
  gl_Position = vec4((pos / size * 2. - 1.) * vec2(1., -1.), 0., 1.);
}`;

const fragment = `#version 300 es
precision highp float;
precision highp int;
uniform sampler2D atlas;
uniform int mode;
uniform float time;
uniform float sourceHeight;
uniform vec3 cover;
in vec2 uv;
in float alpha;
out vec4 color;
void main() {
  vec2 extent = vec2(textureSize(atlas, 0));
  if (mode == 1) {
    vec2 tile = (gl_PointCoord - .5) * vec2(11. / 8., 1.) + .5;
    if (tile.x < 0. || tile.x > 1. || alpha <= 0.) discard;
    color = texture(atlas, (uv + tile * vec2(6.,8.)) / extent) * alpha;
  } else if (mode == 0) {
    float y = uv.y / sourceHeight;
    float edge = max(0., 1.28 - time * 3.7);
    float mask = clamp((y - edge) / .28 + 1., 0., 1.);
    color = vec4(.047, .098, .157, 1.) * mask;
    if (time < .56) {
      float local = time - (1. - floor(y * 32.) / 32.) * .26;
      float opacity = smoothstep(0., .09, local) * (1. - smoothstep(.08, .3, local));
      vec4 glyph = texture(atlas, uv / extent) * opacity;
      color = glyph + color * (1. - glyph.a);
    }
  } else {
    vec4 glyph = texture(atlas, uv / extent);
    vec4 tint = vec4(cover.rgb / 255., 1.) * .45;
    float start = .46;
    color = (glyph + tint * (1. - glyph.a)) * smoothstep(start, start + .13, time) * (1. - smoothstep(start + .14,start + .21,time));
  }
}`;

// Keep one program per mounted Hero. Upload the character sheets and trajectories once per turn.
// 大屏挂载期间复用同一程序，每次翻页只上传一次字符图和轨迹。
export function particleRenderer(initialWidth: number, initialHeight: number) {
  const canvas = document.createElement("canvas");
  // Size the backing store before creating WebGL to avoid two synchronous resizes on first input.
  // 创建 WebGL 前确定画布像素尺寸，避免第一次下滑时同步重建两次缓冲区。
  function resize(width: number, height: number) {
    if (canvas.width !== Math.floor(width)) canvas.width = width;
    if (canvas.height !== Math.floor(height)) canvas.height = height;
  }
  resize(initialWidth, initialHeight);
  const gl = canvas.getContext("webgl2", {
    antialias: false,
    depth: false,
    failIfMajorPerformanceCaveat: true,
  });
  if (!gl) return;
  const program = gl.createProgram();
  if (!program) return;
  for (const [type, code] of [
    [gl.VERTEX_SHADER, vertex],
    [gl.FRAGMENT_SHADER, fragment],
  ] as const) {
    const shader = gl.createShader(type);
    if (!shader) return;
    gl.shaderSource(shader, code);
    gl.compileShader(shader);
    gl.attachShader(program, shader);
    gl.deleteShader(shader);
  }
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
    gl.deleteProgram(program);
    return;
  }
  const location = (name: string) => gl.getUniformLocation(program, name);
  const size = location("size"),
    density = location("scale"),
    time = location("time"),
    mode = location("mode"),
    box = location("box"),
    crop = location("crop"),
    cover = location("cover"),
    sourceHeight = location("sourceHeight");
  const max = gl.getParameter(gl.MAX_TEXTURE_SIZE);
  const buffer = gl.createBuffer();
  const texture = gl.createTexture();
  if (!buffer || !texture) return;
  gl.useProgram(program);
  gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
  for (let i = 0; i < 3; i++) {
    gl.enableVertexAttribArray(i);
    gl.vertexAttribPointer(i, 4, gl.FLOAT, false, 48, i * 16);
  }
  gl.bindTexture(gl.TEXTURE_2D, texture);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
  gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
  gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
  const prepare = (
    width: number,
    height: number,
    scale: number,
    source: Art,
    targets: { rect: DOMRect; art?: Art }[],
    points: Point[],
  ) => {
    if (gl.isContextLost() || points.length < 4) return;
    // Each sheet occupies a vertical range in one texture. Offsets are in source pixels.
    // 字符图纵向拼入同一张纹理，偏移量以原图像素为单位。
    const sheets = new Map<HTMLCanvasElement, number>();
    let w = 0,
      h = 0;
    for (const art of [source, ...targets.map(({ art }) => art)]) {
      if (!art || sheets.has(art.canvas)) continue;
      sheets.set(art.canvas, h);
      h += art.canvas.height;
      w = Math.max(w, art.canvas.width);
    }
    if (w > max || h > max) return;
    resize(width * scale, height * scale);
    gl.viewport(0, 0, canvas.width, canvas.height);
    gl.texImage2D(
      gl.TEXTURE_2D,
      0,
      gl.RGBA,
      w,
      h,
      0,
      gl.RGBA,
      gl.UNSIGNED_BYTE,
      null,
    );
    for (const [sheet, y] of sheets)
      gl.texSubImage2D(
        gl.TEXTURE_2D,
        0,
        0,
        y,
        gl.RGBA,
        gl.UNSIGNED_BYTE,
        sheet,
      );
    const data = new Float32Array(points.length * 12);
    points.forEach((p, i) => {
      const a = p.ink!,
        b = p.end!;
      data.set(
        [
          p.x,
          p.y,
          p.tx,
          p.ty,
          p.dx,
          p.dy,
          p.delay,
          p.depth,
          a.x,
          a.y + sheets.get(a.canvas)!,
          b.x,
          b.y + sheets.get(b.canvas)!,
        ],
        i * 12,
      );
    });
    gl.bufferData(gl.ARRAY_BUFFER, data, gl.STATIC_DRAW);
    gl.uniform2f(size, width, height);
    gl.uniform1f(density, scale);
    gl.uniform1f(sourceHeight, source.canvas.height);
    gl.clearColor(0.047, 0.098, 0.157, 1);
    let solid = false;
    const draw = (t: number, count: number, showCovers: boolean) => {
      // During the final fade only the layer opacity changes.
      // 最后淡出时只更新图层透明度。
      if (t >= 0.82) {
        if (!solid) gl.clear(gl.COLOR_BUFFER_BIT);
        solid = true;
        return;
      }
      solid = false;
      gl.uniform1f(time, t);
      gl.uniform1i(mode, 0);
      gl.disable(gl.BLEND);
      gl.uniform4f(box, 0, 0, width, height);
      gl.uniform4f(crop, 0, 0, source.canvas.width, source.canvas.height);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
      gl.enable(gl.BLEND);
      gl.uniform1i(mode, 1);
      gl.drawArrays(gl.POINTS, 0, count);
      if (!showCovers || t <= 0.46) return;
      gl.uniform1i(mode, 2);
      for (const { art, rect } of targets) {
        if (!art) continue;
        gl.uniform3fv(cover, art.tint);
        gl.uniform4f(box, rect.left, rect.top, rect.width, rect.height);
        gl.uniform4f(
          crop,
          0,
          sheets.get(art.canvas)!,
          art.canvas.width,
          art.canvas.height,
        );
        gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
      }
    };
    return { canvas, draw, contextLost: () => gl.isContextLost() };
  };
  const release = () => {
    canvas.width = canvas.height = 1;
    gl.texImage2D(
      gl.TEXTURE_2D,
      0,
      gl.RGBA,
      1,
      1,
      0,
      gl.RGBA,
      gl.UNSIGNED_BYTE,
      null,
    );
    gl.bufferData(gl.ARRAY_BUFFER, 0, gl.STATIC_DRAW);
  };
  const dispose = () => {
    gl.useProgram(null);
    gl.deleteBuffer(buffer);
    gl.deleteTexture(texture);
    gl.deleteProgram(program);
  };
  return { prepare, release, dispose };
}
