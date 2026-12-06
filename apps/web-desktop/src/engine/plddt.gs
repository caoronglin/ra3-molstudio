Shader "MolStudio/AlphaFoldPLDDT" {
  SubShader "Default" {
    Pass "Forward" {
      struct a2v {
        vec4 POSITION;
        vec3 NORMAL;
        float TEXCOORD_0; // pLDDT confidence (0-100)
      };
      struct v2f {
        vec3 vNormal;
        float vPlddt;
      };
      mat4 renderer_MVPMat;
      mat4 renderer_NormalMat;
      vec3 u_LightDir;

      v2f vert(a2v v) {
        v2f o;
        gl_Position = renderer_MVPMat * v.POSITION;
        o.vNormal = normalize(mat3(renderer_NormalMat) * v.NORMAL);
        o.vPlddt = v.TEXCOORD_0;
        return o;
      }

      vec3 plddtColor(float p) {
        if (p >= 90.0) return vec3(0.0, 0.325, 0.839);   // Very high (>90)
        if (p >= 70.0) return vec3(0.396, 0.796, 0.953); // Confident (70-90)
        if (p >= 50.0) return vec3(1.0, 0.859, 0.075);   // Low (50-70)
        return vec3(1.0, 0.490, 0.271);                  // Very low IDR (<50)
      }

      void frag(v2f i) {
        vec3 base = plddtColor(i.vPlddt);
        float diff = max(dot(normalize(i.vNormal), normalize(u_LightDir)), 0.2);
        // PyMOL-style subtle rim highlight
        float rim = pow(1.0 - max(dot(normalize(i.vNormal), vec3(0.0, 0.0, 1.0)), 0.0), 2.5);
        gl_FragColor = vec4(base * diff + vec3(0.18) * rim, 1.0);
      }
    }
  }
}
